//! The background jobs declared in contract/jobs.toml.

use std::sync::OnceLock;

use seha_core::haul::{Queue, Worker};

/// Sends jobs, from handlers and controllers:
///
/// ```ignore
/// jobs::queue().send("mail.welcome", &Value::object([("to", Value::from(email))]), 0.0)?;
/// ```
static QUEUE: OnceLock<Queue> = OnceLock::new();

pub fn set_queue(q: Queue) {
    let _ = QUEUE.set(q);
}

/// The project queue; None when the database is not opened by this core.
#[allow(dead_code)]
pub fn queue() -> Option<&'static Queue> {
    QUEUE.get()
}

/// Gives each declared job its handler. ./lode haul refuses to start while a
/// job has none.
///
/// ```ignore
/// w.handle("mail.welcome", |input| {
///     let to = input.get("to").and_then(Value::as_str).unwrap_or("");
///     send_welcome(to)
/// })?;
/// ```
pub fn register(_w: &mut Worker) -> Result<(), String> {
    Ok(())
}
