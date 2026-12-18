//! Runs the seha program of the pinned version, downloaded once and checked by SHA-256.

use sha2::{Digest, Sha256};
use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode};
use std::{env, fs};

const VERSION: &str = "0.1.0";
const SUMS: &[(&str, &str)] = &[
    (
        "seha-darwin-amd64",
        "0d8e761d1eefc08d54c9566a146c95027d85a910bff67f5eca57e295d873bf39",
    ),
    (
        "seha-darwin-arm64",
        "82159f9b6c1c2b237bede4e18f4e57bb408e9a905541e96569600255444868a2",
    ),
    (
        "seha-linux-amd64",
        "e9caf939c0e338711d3e8a7b2e3b1965e73c297d9e0f13d36daf72df194caa98",
    ),
    (
        "seha-linux-arm64",
        "eabee91afc8b2ffb99a5a555bf9eb2cfd32677c27d389856548dbc046be0c8f4",
    ),
    (
        "seha-windows-amd64.exe",
        "43006ba79b0dadc12bd0930412ef038d89f7a8ee3dddda0b0b4282d9f5ec589f",
    ),
];

fn sha256(data: &[u8]) -> String {
    Sha256::digest(data)
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect()
}

fn fail(msg: String) -> ExitCode {
    eprintln!("seha: {msg}");
    ExitCode::from(1)
}

fn cache_dir() -> PathBuf {
    if let Some(x) = env::var_os("XDG_CACHE_HOME") {
        return PathBuf::from(x).join("seha").join(VERSION);
    }
    let home = env::var_os("HOME")
        .or_else(|| env::var_os("USERPROFILE"))
        .map(PathBuf::from)
        .unwrap_or_else(env::temp_dir);
    home.join(".cache").join("seha").join(VERSION)
}

fn valid(path: &Path, want: &str) -> bool {
    fs::read(path).map(|d| sha256(&d) == want).unwrap_or(false)
}

fn main() -> ExitCode {
    let os = match env::consts::OS {
        "macos" => "darwin",
        "linux" => "linux",
        "windows" => "windows",
        other => return fail(format!("no build for {other}")),
    };
    let arch = match env::consts::ARCH {
        "aarch64" => "arm64",
        "x86_64" => "amd64",
        other => return fail(format!("no build for {other}")),
    };
    let name = format!(
        "seha-{os}-{arch}{}",
        if os == "windows" { ".exe" } else { "" }
    );
    let Some((_, want)) = SUMS.iter().find(|(n, _)| *n == name) else {
        return fail(format!("no build for {os} {arch}"));
    };
    let dir = cache_dir();
    let exe = dir.join(&name);
    if !valid(&exe, want) {
        if let Err(e) = fs::create_dir_all(&dir) {
            return fail(format!("cannot create {}: {e}", dir.display()));
        }
        let url = format!(
            "https://github.com/seha-framework/seha-cli/releases/download/v{VERSION}/{name}"
        );
        let tmp = dir.join(format!("{name}.tmp{}", std::process::id()));
        let ok = Command::new("curl")
            .args(["-fsSL", "-o"])
            .arg(&tmp)
            .arg(&url)
            .status()
            .map(|s| s.success())
            .unwrap_or(false);
        if !ok || !valid(&tmp, want) {
            let _ = fs::remove_file(&tmp);
            return fail(format!(
                "download of {url} failed or its SHA-256 does not match"
            ));
        }
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let _ = fs::set_permissions(&tmp, fs::Permissions::from_mode(0o755));
        }
        if let Err(e) = fs::rename(&tmp, &exe) {
            return fail(format!("cannot write {}: {e}", exe.display()));
        }
    }
    match Command::new(&exe).args(env::args_os().skip(1)).status() {
        Ok(s) => ExitCode::from(s.code().unwrap_or(1) as u8),
        Err(e) => fail(format!("cannot run {}: {e}", exe.display())),
    }
}
