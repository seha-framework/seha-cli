@echo off
rem Local SEHA CLI for this Rust project (Windows).
cd /d "%~dp0"
cargo run --quiet --bin lode -- %*
