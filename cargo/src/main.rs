//! Runs the seha program of the pinned version, downloaded once and checked by SHA-256.

use sha2::{Digest, Sha256};
use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode};
use std::{env, fs};

const VERSION: &str = "0.1.1";
const SUMS: &[(&str, &str)] = &[
    (
        "seha-darwin-amd64",
        "9650d502ec5fd3e5b2b21fddaa4b0d589611b2a9674ec1f99bc12bff2d391567",
    ),
    (
        "seha-darwin-arm64",
        "fbd63d07a967ee912b641c2b7db5335d1bf3bd19954c5cebdf3ba5ecea6702a4",
    ),
    (
        "seha-linux-amd64",
        "36351ce9d79af0d8df032370035dccc995bc82f4706337418b4179486c6b575d",
    ),
    (
        "seha-linux-arm64",
        "65718c75d61ffc81f2d25be982761196ffc70ff2e46fe89c6e997a25a07f5f30",
    ),
    (
        "seha-windows-amd64.exe",
        "c7ce5e6692fdd1f8d4569f55a621890d3a83788601805d9482ea1897507bc1f6",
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
