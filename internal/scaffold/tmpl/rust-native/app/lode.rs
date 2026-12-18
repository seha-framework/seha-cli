//! Local SEHA CLI of this project: ./lode run, routes, contract:check...

use std::process::ExitCode;

fn main() -> ExitCode {
    seha_core::lode::main()
}
