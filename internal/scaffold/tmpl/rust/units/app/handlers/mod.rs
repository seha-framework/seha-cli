use seha_core::Value;
use seha_core::unit::Server;

pub fn register(unit: &mut Server) {
    // Route app.whoami (GET /v1/me): who the gateway says is calling.
    unit.handle(
        "app.whoami",
        |r| {
            let sub = r.require_subject()?.to_string();
            let scopes = r.scopes.iter().cloned().map(Value::Str).collect();
            Ok(Value::object([
                ("sub", Value::Str(sub)),
                ("scopes", Value::Array(scopes)),
                ("unit", Value::Str("rust".into())),
            ]))
        },
        None,
    );
}
