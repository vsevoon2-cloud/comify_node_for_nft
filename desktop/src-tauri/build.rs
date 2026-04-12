use std::path::Path;

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let protoc = protoc_bin_vendored::protoc_bin_path()?;
    std::env::set_var("PROTOC", protoc.as_os_str());
    let proto_root = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../packages/contracts/proto");
    let execution = proto_root.join("execution/v1/execution.proto");
    let metadata = proto_root.join("metadata/v1/metadata.proto");
    tonic_build::configure()
        .build_server(false)
        .compile_protos(&[execution.as_path(), metadata.as_path()], &[proto_root.as_path()])?;
    tauri_build::build();
    Ok(())
}
