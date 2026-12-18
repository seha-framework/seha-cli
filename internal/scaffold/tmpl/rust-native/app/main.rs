//! Application entry point. Start it with ./lode run.

mod controllers;
mod handlers;
mod jobs;
mod models;

use std::path::Path;
use std::process::ExitCode;
use std::sync::Arc;

use seha_core::auth::sqlstore::SqlStores;
use seha_core::auth::{MemoryAccounts, Service, Stores};
use seha_core::gateway::{Kernel, Options};
use seha_core::haul;
use seha_core::mvc;
use seha_core::repo::Db;

fn main() -> ExitCode {
    let root = Path::new(".");
    let mut k = match Kernel::boot(Options::new(root)) {
        Ok(k) => k,
        Err(e) => {
            eprintln!("start refused:\n{e}");
            return ExitCode::FAILURE;
        }
    };
    handlers::register(&mut k);

    // SQLite, PostgreSQL and MySQL: accounts and sessions live in the project
    // database (lode strata:lay). Other databases are not opened by this core
    // yet: accounts stay in memory.
    let driver = k.config().str("database", "driver");
    let database = if matches!(driver, "sqlite" | "postgres" | "mysql") {
        match seha_core::data::open_project(root, k.config()) {
            Ok(db) => Some(db),
            Err(e) => {
                eprintln!("start refused:\n{e}");
                return ExitCode::FAILURE;
            }
        }
    } else {
        None
    };
    if let Some(d) = &database {
        match haul::Queue::open(root, d.clone()) {
            Ok(q) => jobs::set_queue(q),
            Err(e) => {
                eprintln!("start refused:\n{e}");
                return ExitCode::FAILURE;
            }
        }
    }
    if haul::worker_mode() {
        // Started by ./lode haul: run the jobs of contract/jobs.toml, no HTTP.
        let Some(q) = jobs::queue() else {
            let msg = seha_core::i18n::tf(
                "database %s: the Rust core opens SQLite, PostgreSQL and MySQL only",
                &[&driver],
            );
            eprintln!("start refused:\n{msg}");
            return ExitCode::FAILURE;
        };
        let mut w = q.worker();
        if let Err(e) = jobs::register(&mut w) {
            eprintln!("start refused:\n{e}");
            return ExitCode::FAILURE;
        }
        return match w.serve() {
            Ok(()) => ExitCode::SUCCESS,
            Err(e) => {
                eprintln!("{e}");
                ExitCode::FAILURE
            }
        };
    }
    let db: Option<Arc<dyn Db>> = database.map(|d| d as Arc<dyn Db>);
    let (accounts, stores): (Arc<dyn seha_core::auth::Accounts>, Stores) = match &db {
        Some(db) => {
            let s = SqlStores::new(db.clone());
            (s.clone(), Stores { revocations: Some(s.clone()), refresh: Some(s.clone()), pages: Some(s) })
        }
        None => (Arc::new(MemoryAccounts::default()), Stores::default()),
    };
    let sessions = match Service::new(k.config(), root, accounts, stores) {
        Ok(s) => Arc::new(s),
        Err(e) => {
            eprintln!("start refused:\n{e}");
            return ExitCode::FAILURE;
        }
    };
    sessions.register(&mut k);

    let opts = mvc::Options { db, cursor_key: sessions.cursor_key() };
    if let Err(e) = mvc::mount(&mut k, opts, controllers::all()) {
        eprintln!("start refused:\n{e}");
        return ExitCode::FAILURE;
    }

    match k.serve() {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            eprintln!("{e}");
            ExitCode::FAILURE
        }
    }
}
