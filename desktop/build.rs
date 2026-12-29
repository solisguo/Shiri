fn main() {
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() == Ok("windows") {
        println!("cargo:rerun-if-changed=../native/Shiri.rc");
        println!("cargo:rerun-if-changed=../native/Shiri.ico");
        embed_resource::compile(
            "../native/Shiri.rc",
            embed_resource::ParamsIncludeDirs(["../native"]),
        )
        .manifest_required()
        .expect("could not embed the Shiri application icon");
    }
}
