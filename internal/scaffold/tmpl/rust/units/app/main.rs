//! Entry point of the Rust unit. Started by ./lode run, never exposed to the
//! network: the gateway authenticates every call before it reaches this process.

mod handlers;

use std::path::Path;
use std::process::ExitCode;

use seha_core::unit::{Server, token_from_env};

fn main() -> ExitCode {
    let run = || -> Result<(), String> {
        let mut unit = Server::new(token_from_env()?);
        handlers::register(&mut unit);
        unit.serve_models(Path::new("."), "app", None)?;
        let sock = std::env::var("SEHA_UNIT_SOCKET").map_err(|_| "SEHA_UNIT_SOCKET is not set")?;
        unit.serve(Path::new(&sock))
    };
    match run() {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            eprintln!("unit app: {e}");
            ExitCode::FAILURE
        }
    }
}
