// Test-only adapter for the pinned Nexus source tree.
#[allow(dead_code)]
#[path = "../../crates/nexus-workflow/tests/common/mod.rs"]
mod common;
use super::{compile, Recipe, Step};
use common::*;
use nexus_capability::{Catalog, Effect, TypeKind};
use nexus_workflow::{Format, Workflow};
use serde_json::json;
use std::collections::BTreeSet;

fn convert(recipe: &Recipe) -> Result<(Catalog, Workflow), &'static str> {
    let (strategy, steps, branches) = recipe.plan_key();
    if strategy != "linear" || !branches.is_empty() {
        return Err("unsupported organization");
    }
    let mut catalog = Catalog::default();
    catalog
        .register_type(ty("run"), TypeKind::Resource)
        .unwrap();
    for kind in ["counts", "summary", "description"] {
        catalog.register_type(ty(kind), TypeKind::Value).unwrap();
    }
    let mut nodes = Vec::new();
    let mut from = input("run");
    for step in steps {
        let (id, src, dst, permission) = match step {
            Step::ReadCounts => ("read-counts", "run", "counts", "read-counts"),
            Step::ResearchStatus => ("research-status", "run", "counts", "research-status"),
            Step::Summarize => ("summarize", "counts", "summary", "progress"),
            Step::Describe => ("describe", "summary", "description", "progress"),
            Step::Exceptions => ("exceptions", "summary", "description", "progress"),
        };
        let mut cap = contract(id, &[("arg", src)], &[("value", dst)], None);
        if src == "run" {
            cap.effect = Effect::Read;
        }
        cap.permissions.insert(n(permission));
        catalog.register(cap).map_err(|_| "invalid contract")?;
        nodes.push(node(id, id, vec![("arg", from)]));
        from = output(id, "value");
    }
    let last = nodes.last().ok_or("empty")?.id.clone();
    Ok((
        catalog,
        Workflow {
            format: Format::V1,
            id: n(&recipe.id),
            revision: n("fixture"),
            inputs: vec![port("run", "run")],
            nodes,
            outputs: vec![export("result", last.as_str(), "value")],
        },
    ))
}

fn compare(recipe: &Recipe) {
    let (catalog, graph) = convert(recipe).unwrap();
    let plan = nexus_workflow::compile(&graph, &catalog).unwrap();
    let signatures = recipe.describe()["signatures"].as_array().unwrap().clone();
    assert_eq!(signatures.last().unwrap()["output"], "description");
    for (step, old) in plan.steps().iter().zip(signatures) {
        assert_eq!(
            step.contract.permissions,
            [n(old["permission"].as_str().unwrap())].into()
        );
        assert_eq!(step.contract.effect == Effect::Read, old["input"] == "run");
    }
    assert_eq!(plan.outputs()[&n("result")].ty, ty("description"));
    assert_eq!(
        plan.steps()
            .iter()
            .filter(|s| s.contract.effect == Effect::Read)
            .count(),
        1
    );
    let rights: BTreeSet<_> = plan
        .steps()
        .iter()
        .flat_map(|s| s.contract.permissions.iter().map(|p| p.as_str()))
        .collect();
    let legacy: BTreeSet<String> = serde_json::from_value(json!(recipe.permissions())).unwrap();
    assert_eq!(rights, legacy.iter().map(String::as_str).collect());
    assert_eq!(
        json!(plan
            .steps()
            .iter()
            .map(|s| s.id.as_str())
            .collect::<Vec<_>>()),
        json!(recipe.plan_key().1)
    );
}

#[test]
fn shipped_recipes() {
    let recipes = compile(include_bytes!("../../compositions.json")).unwrap();
    for id in ["overview", "brief", "exceptions"] {
        compare(&recipes[id]);
    }
}

#[test]
fn expand_reference_but_reject_join() {
    let recipes = compile(
        br#"[
    {"id":"base","label":"base","steps":["read-counts","summarize"]},
    {"id":"a","label":"a","steps":[{"use":"base"},"describe"]},
    {"id":"b","label":"b","steps":[{"use":"base"},"exceptions"]},
    {"id":"pair","label":"pair","steps":[{"join":["a","b"]}]}
    ]"#,
    )
    .unwrap();
    compare(&recipes["a"]);
    compare(&recipes["b"]);
    assert!(matches!(
        convert(&recipes["pair"]),
        Err("unsupported organization")
    ));
}

#[test]
fn bad_edges_fail_before_execution() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    defs.as_array_mut().unwrap().push(json!({"id":"bad","label":"bad","steps":[{"organize":"unknown","inputs":["brief","exceptions"]}]}));
    assert!(compile(&serde_json::to_vec(&defs).unwrap()).is_err());
    let recipes = compile(include_bytes!("../../compositions.json")).unwrap();
    let (catalog, mut graph) = convert(&recipes["overview"]).unwrap();
    graph.nodes[0].after.push(n("describe"));
    assert!(matches!(
        nexus_workflow::compile(&graph, &catalog),
        Err(nexus_workflow::Error::Cycle)
    ));
    graph.nodes[0].after.clear();
    graph.nodes[2].inputs[0].from = output("read-counts", "value");
    assert!(matches!(
        nexus_workflow::compile(&graph, &catalog),
        Err(nexus_workflow::Error::TypeMismatch(..))
    ));
}
