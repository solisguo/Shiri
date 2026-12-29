//! Platform-specific data homes and lifetime of the bundled local service.
use crate::service::Request;
use std::{
    path::PathBuf,
    process::{Child, Command, Stdio},
    sync::Mutex,
    thread,
    time::Duration,
};

static CHILD: Mutex<Option<Child>> = Mutex::new(None);

pub fn home() -> PathBuf {
    let key = if cfg!(windows) { "USERPROFILE" } else { "HOME" };
    std::env::var_os(key)
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("."))
}

pub fn data_path() -> PathBuf {
    #[cfg(target_os = "macos")]
    {
        home().join("Library/Application Support/Shiri")
    }
    #[cfg(windows)]
    {
        std::env::var_os("LOCALAPPDATA")
            .map(PathBuf::from)
            .unwrap_or_else(|| home().join("AppData/Local"))
            .join("Shiri")
    }
    #[cfg(not(any(target_os = "macos", windows)))]
    {
        std::env::var_os("XDG_DATA_HOME")
            .map(PathBuf::from)
            .unwrap_or_else(|| home().join(".local/share"))
            .join("shiri")
    }
}

fn ready() -> Result<bool, String> {
    let status = match Request::get("status", &[]).execute() {
        Ok(status) => status,
        Err(_) => return Ok(false),
    };
    if status["storage"] != "sqlite" {
        return Err("端口已被其他服务占用，或旧版拾日尚未迁移至 SQLite。".into());
    }
    Ok(true)
}

pub fn start_service() -> Result<(), String> {
    let mut slot = CHILD.lock().map_err(|_| "无法读取后台状态")?;
    if ready()? {
        return Ok(());
    }
    if cfg!(debug_assertions) && option_env!("SHIRI_PREVIEW").is_some() {
        return Err("请先启动独立的预览服务。".into());
    }
    let data = data_path();
    std::fs::create_dir_all(&data).map_err(|e| format!("无法创建数据目录，{e}"))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(&data, std::fs::Permissions::from_mode(0o700))
            .map_err(|e| e.to_string())?;
    }
    let exe = std::env::current_exe().map_err(|e| e.to_string())?;
    let folder = exe.parent().ok_or("找不到程序目录")?;
    let binary = if cfg!(windows) {
        "shiri-service.exe"
    } else {
        "shiri-service"
    };
    let mut service = folder.join(binary);
    if cfg!(target_os = "macos") && !service.is_file() {
        service = folder.join("../Resources").join(binary);
    }
    if !service.is_file() {
        return Err("找不到 shiri-service，请先启动本机服务或重新安装完整的 Shiri。".into());
    }
    let log = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(data.join("service.log"))
        .map_err(|e| e.to_string())?;
    let mut cmd = Command::new(service);
    cmd.arg("desktop")
        .current_dir(&data)
        .stdin(Stdio::piped())
        .stdout(Stdio::null())
        .stderr(log);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        cmd.creation_flags(0x08000000);
    }
    #[cfg(target_os = "macos")]
    {
        let mut paths = vec![
            PathBuf::from("/opt/homebrew/bin"),
            PathBuf::from("/usr/local/bin"),
        ];
        paths.extend(std::env::split_paths(
            &std::env::var_os("PATH").unwrap_or_default(),
        ));
        if let Ok(path) = std::env::join_paths(paths) {
            cmd.env("PATH", path);
        }
    }
    let mut child = cmd.spawn().map_err(|e| format!("无法启动本机服务，{e}"))?;
    for _ in 0..50 {
        thread::sleep(Duration::from_millis(120));
        if ready()? {
            *slot = Some(child);
            return Ok(());
        }
        if child.try_wait().map_err(|e| e.to_string())?.is_some() {
            break;
        }
    }
    Err("本机服务启动失败，请打开数据目录检查 service.log。".into())
}

pub fn shutdown() {
    if let Ok(mut slot) = CHILD.lock()
        && let Some(mut child) = slot.take()
    {
        drop(child.stdin.take());
        let _ = child.wait();
    }
}
