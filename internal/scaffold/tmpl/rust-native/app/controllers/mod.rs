//! The controllers of the resources declared in contract/routes.toml.

use std::collections::BTreeMap;

use seha_core::mvc::Controller;

/// Controllers by resource name. An action left as None gets the default
/// behaviour: the operation of the same name on the model's repository.
pub fn all() -> BTreeMap<String, Controller> {
    BTreeMap::new()
}
