// Test-only adapter for the pinned Nexus source tree.
#[allow(dead_code)]
#[path = "../../crates/nexus-workflow/tests/common/mod.rs"]
mod common;
use super::{compile, Recipe, Step};
use common::*;
use nexus_capability::{Catalog, Effect, TypeKind};
use nexus_core::Name;
use nexus_workflow::{Format, Workflow};
use serde_json::json;
use std::collections::{BTreeMap, BTreeSet};

// Fixture-only formatting metadata. Labels are data, never port identifiers.
type Reports = BTreeMap<Name, Vec<String>>;
struct Presentation {
    recipe: Name,
    revision: Name,
    labels: Reports,
}
impl Presentation {
    fn bind(&self, plan: &nexus_workflow::Plan<'_>) -> Result<&Reports, &'static str> {
        if plan.id() != &self.recipe || plan.revision() != &self.revision {
            return Err("presentation mismatch");
        }
        Ok(&self.labels)
    }
}
fn add_report(
    catalog: &mut Catalog,
    nodes: &mut Vec<nexus_workflow::Node>,
    reports: &mut Reports,
    parts: Vec<(String, String)>,
) -> Result<String, &'static str> {
    let id = format!("report{}", reports.len());
    let ports: Vec<_> = (0..parts.len()).map(|i| format!("line{i}")).collect();
    let inputs: Vec<_> = ports.iter().map(|p| (p.as_str(), "description")).collect();
    let cap = contract(&id, &inputs, &[("value", "description")], None);
    catalog
        .register(cap)
        .map_err(|_| "invalid report contract")?;
    let args = ports
        .iter()
        .zip(&parts)
        .map(|(p, (_, source))| (p.as_str(), output(source, "value")))
        .collect();
    nodes.push(node(&id, &id, args));
    reports.insert(n(&id), parts.into_iter().map(|(label, _)| label).collect());
    Ok(id)
}

// Expand each presentation occurrence separately, retaining one shared summary.
fn add_branch(
    recipe: &Recipe,
    branch: super::TextOutput,
    summary: &str,
    catalog: &mut Catalog,
    nodes: &mut Vec<nexus_workflow::Node>,
    reports: &mut Reports,
    registered: &mut BTreeSet<&'static str>,
) -> Result<String, &'static str> {
    let op = match branch {
        super::TextOutput::Step(Step::Describe) => "describe",
        super::TextOutput::Step(Step::Exceptions) => "exceptions",
        super::TextOutput::Strategy("report") => {
            let mut parts = Vec::new();
            for (key, child) in recipe.plan_key().2 {
                let nested = &recipe.branches[&key];
                let id = add_branch(nested, child, summary, catalog, nodes, reports, registered)?;
                parts.push((nested.label.clone(), id));
            }
            return add_report(catalog, nodes, reports, parts);
        }
        _ => return Err("unsupported branch"),
    };
    if registered.insert(op) {
        let mut cap = contract(op, &[("arg", "summary")], &[("value", "description")], None);
        cap.permissions.insert(n("progress"));
        catalog
            .register(cap)
            .map_err(|_| "invalid branch contract")?;
    }
    let id = format!("branch{}", nodes.len());
    nodes.push(node(&id, op, vec![("arg", output(summary, "value"))]));
    Ok(id)
}

fn convert(recipe: &Recipe) -> Result<(Catalog, Workflow, Presentation), &'static str> {
    let (strategy, steps, branches) = recipe.plan_key();
    if !matches!(strategy, "linear" | "join" | "report") {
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
    let mut outputs = vec![export("result", last.as_str(), "value")];
    let mut reports = Reports::new();
    if strategy != "linear" {
        let mut parts = Vec::new();
        outputs.clear();
        let mut registered = BTreeSet::new();
        for (key, branch) in branches {
            let id = add_branch(
                &recipe.branches[&key],
                branch,
                last.as_str(),
                &mut catalog,
                &mut nodes,
                &mut reports,
                &mut registered,
            )?;
            if strategy == "report" {
                parts.push((recipe.branches[&key].label.clone(), id));
                continue;
            }
            let key = nexus_core::Name::new(key).map_err(|_| "invalid export")?;
            outputs.push(export(key.as_str(), &id, "value"));
        }
        if strategy == "report" {
            let id = add_report(&mut catalog, &mut nodes, &mut reports, parts)?;
            outputs.push(export("result", &id, "value"));
        }
    }
    let recipe_id = Name::new(recipe.id.clone()).map_err(|_| "invalid recipe id")?;
    let revision = Name::new(recipe.revision.clone()).map_err(|_| "invalid revision")?;
    Ok((
        catalog,
        Workflow {
            format: Format::V1,
            id: recipe_id.clone(),
            revision: revision.clone(),
            inputs: vec![port("run", "run")],
            nodes,
            outputs,
        },
        Presentation {
            recipe: recipe_id,
            revision,
            labels: reports,
        },
    ))
}

fn compare(recipe: &Recipe) {
    let (catalog, graph, _) = convert(recipe).unwrap();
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
fn shared_reference_join() {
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
    compare_composite(&recipes["pair"]);
}

#[test]
fn bad_edges_fail_before_execution() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    defs.as_array_mut().unwrap().push(json!({"id":"bad","label":"bad","steps":[{"organize":"unknown","inputs":["brief","exceptions"]}]}));
    assert!(compile(&serde_json::to_vec(&defs).unwrap()).is_err());
    let recipes = compile(include_bytes!("../../compositions.json")).unwrap();
    let (catalog, mut graph, _) = convert(&recipes["overview"]).unwrap();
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

// Execute only the fixture contracts, following compiled data edges. Each
// provider call changes the observation so duplicate reads cannot go unnoticed.
fn reading(calls: &mut usize, failed: u64) -> crate::source::Reading {
    *calls += 1;
    crate::source::Reading {
        source: "fixture".into(),
        scope: crate::source::Scope::Whole,
        counts: crate::progress::Counts {
            total: 10,
            completed: 5,
            failed,
            interrupted: 0,
        },
        read_at_ms: *calls as u128,
        finished: Some(false),
    }
}

fn compare_composite(recipe: &Recipe) {
    use nexus_workflow::Source;
    use std::collections::BTreeMap;
    let (catalog, mut graph, reports) = convert(recipe).unwrap();
    graph.nodes.reverse();
    for node in &mut graph.nodes {
        node.inputs.reverse();
    }
    let plan = nexus_workflow::compile(&graph, &catalog).unwrap();
    let reports = reports.bind(&plan).unwrap();
    let expected: BTreeSet<String> = serde_json::from_value(json!(recipe.permissions())).unwrap();
    let rights: BTreeSet<_> = plan
        .steps()
        .iter()
        .flat_map(|s| s.contract.permissions.iter().map(|p| p.as_str().to_owned()))
        .collect();
    assert_eq!(rights, expected);
    for failed in [0, 2] {
        let mut baseline_calls = 0;
        let old = super::compute(reading(&mut baseline_calls, failed), false).unwrap();
        let expected = super::render(old, Some(recipe)).unwrap();
        let mut calls = 0;
        let mut reads = BTreeMap::new();
        let mut summaries = BTreeMap::new();
        let mut texts = BTreeMap::new();
        for step in plan.steps() {
            if let Some(labels) = reports.get(&step.contract.id.name) {
                let lines: Vec<_> = labels
                    .iter()
                    .enumerate()
                    .map(|(i, label)| {
                        let Source::Output(out) = &step.inputs[&n(&format!("line{i}"))] else {
                            panic!("missing line")
                        };
                        let text = texts.remove(&out.node).unwrap();
                        format!("{label}：{text}")
                    })
                    .collect();
                texts.insert(step.id.clone(), lines.join("\n"));
                continue;
            }
            let source = &step.inputs[&n("arg")];
            let op = step.contract.id.name.as_str();
            match source {
                Source::Input { input } => {
                    assert_eq!(input, &n("run"));
                    assert_eq!(json!(op), json!(recipe.plan_key().1[0]));
                    reads.insert(step.id.clone(), reading(&mut calls, failed));
                }
                Source::Output(out) => {
                    assert_eq!(out.port, n("value"));
                    if op == "summarize" {
                        let value =
                            super::compute(reads.remove(&out.node).unwrap(), false).unwrap();
                        summaries.insert(step.id.clone(), value);
                    } else {
                        let summary = summaries[&out.node].summary.as_ref().unwrap();
                        let text = match op {
                            "describe" => summary.describe(),
                            "exceptions" => summary.exceptions(),
                            _ => panic!("unexpected contract"),
                        };
                        texts.insert(step.id.clone(), text);
                    }
                }
            }
        }
        assert_eq!(calls, 1);
        assert_eq!(summaries.len(), 1);
        let computed = summaries.into_values().next().unwrap();
        let mut actual = super::render(computed, None).unwrap();
        let mut branches = BTreeMap::new();
        for (key, export) in plan.outputs() {
            assert_eq!(export.ty, ty("description"));
            branches.insert(key.as_str(), texts.remove(&export.from.node).unwrap());
        }
        assert!(texts.is_empty());
        if recipe.plan_key().0 == "report" {
            actual["description"] = json!(branches.remove("result").unwrap());
            assert!(branches.is_empty());
        } else {
            actual["branches"] = json!(branches);
        }
        assert_eq!(actual, expected);
    }
}

#[test]
fn repeated_operation_keeps_distinct_branch_names() {
    let recipes = compile(
        br#"[
      {"id":"a","label":"a","steps":["read-counts","summarize","describe"]},
      {"id":"b","label":"b","steps":[{"use":"a"}]},
      {"id":"pair","label":"pair","steps":[{"join":["b","a"]}]},
      {"id":"report","label":"report","steps":[{"organize":"report","inputs":["b","a"]}]},
      {"id":"nested","label":"nested","steps":[{"join":["report","a"]}]}
    ]"#,
    )
    .unwrap();
    compare_composite(&recipes["pair"]);
    compare_composite(&recipes["nested"]);
    compare_composite(&recipes["report"]);
}

#[test]
fn reject_mixed_reads_before_planning() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    defs.as_array_mut()
        .unwrap()
        .push(json!({"id":"pair","label":"pair","steps":[{"join":["overview","brief"]}]}));
    assert!(compile(&serde_json::to_vec(&defs).unwrap()).is_err());
}

#[test]
fn research_status_join() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    defs.as_array_mut()
        .unwrap()
        .push(json!({"id":"pair","label":"pair","steps":[{"join":["exceptions","brief"]}]}));
    let recipes = compile(&serde_json::to_vec(&defs).unwrap()).unwrap();
    compare_composite(&recipes["pair"]);
}

#[test]
fn ordered_reports_follow_declared_inputs() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    for (id, inputs) in [
        ("forward", ["brief", "exceptions"]),
        ("reverse", ["exceptions", "brief"]),
    ] {
        defs.as_array_mut()
            .unwrap()
            .push(json!({"id":id,"label":id,"steps":[{"organize":"report","inputs":inputs}]}));
    }
    let recipes = compile(&serde_json::to_vec(&defs).unwrap()).unwrap();
    for id in ["forward", "reverse"] {
        compare_composite(&recipes[id]);
    }
}

#[test]
fn nested_reports_in_join_and_report() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    let items = defs.as_array_mut().unwrap();
    items.extend([
      json!({"id":"digest","label":"概览","steps":[{"organize":"report","inputs":["exceptions","brief"]}]}),
      json!({"id":"outer","label":"外层","steps":[{"organize":"report","inputs":["brief","digest"]}]}),
      json!({"id":"bundle","label":"组合","steps":[{"join":["outer","digest","brief"]}]}),
    ]);
    let recipes = compile(&serde_json::to_vec(&defs).unwrap()).unwrap();
    for id in ["outer", "bundle"] {
        compare_composite(&recipes[id]);
    }
    defs.as_array_mut().unwrap().push(json!({"id":"mixed","label":"mixed","steps":[{"organize":"report","inputs":["outer","overview"]}]}));
    assert!(compile(&serde_json::to_vec(&defs).unwrap()).is_err());
}

#[test]
fn compiled_plan_retains_recipe_revision() {
    let mut defs: serde_json::Value =
        serde_json::from_slice(include_bytes!("../../compositions.json")).unwrap();
    defs.as_array_mut().unwrap().extend([
        json!({"id":"inner","label":"inside","steps":[{"organize":"report","inputs":["exceptions","brief"]}]}),
        json!({"id":"outer","label":"outside","steps":[{"join":["inner","brief"]}]}),
    ]);
    let before = compile(&serde_json::to_vec(&defs).unwrap()).unwrap();
    let (catalog, graph, labels) = convert(&before["outer"]).unwrap();
    let old = nexus_workflow::compile(&graph, &catalog).unwrap();
    assert_eq!(old.revision().as_str(), before["outer"].revision);
    defs.as_array_mut()
        .unwrap()
        .iter_mut()
        .find(|v| v["id"] == "exceptions")
        .unwrap()["label"] = json!("更新后的异常说明");
    let after = compile(&serde_json::to_vec(&defs).unwrap()).unwrap();
    // Compare definitions as workspace publication does. Fresh compilation
    // allocates new revisions even for unchanged candidates.
    assert!(before["brief"] == after["brief"]);
    for key in ["exceptions", "inner", "outer"] {
        assert!(before[key] != after[key]);
    }
    let (new_catalog, new_graph, new_labels) = convert(&after["outer"]).unwrap();
    let new = nexus_workflow::compile(&new_graph, &new_catalog).unwrap();
    assert_eq!(new.revision().as_str(), after["outer"].revision);
    assert_ne!(old.revision(), new.revision());
    assert_ne!(labels.bind(&old).unwrap(), new_labels.bind(&new).unwrap());
    assert_eq!(labels.bind(&new), Err("presentation mismatch"));
    assert_eq!(new_labels.bind(&old), Err("presentation mismatch"));
    let mut other = graph.clone();
    other.id = n("other");
    let different = nexus_workflow::compile(&other, &catalog).unwrap();
    assert_eq!(labels.bind(&different), Err("presentation mismatch"));
    compare_composite(&before["outer"]);
    compare_composite(&after["outer"]);
}

#[test]
fn published_snapshot_invalidates_only_changed_plans_even_after_restore() {
    use crate::workspace::Runtime;
    let catalog = |label: &str| {
        let definitions = json!([
            {"id":"keep","label":"fixed","steps":["read-counts","summarize","describe"]},
            {"id":"leaf","label":label,"steps":["read-counts","summarize","exceptions"]},
            {"id":"report","label":"R","steps":[{"organize":"report","inputs":["leaf","keep"]}]},
            {"id":"bundle","label":"B","steps":[{"join":["report","keep"]}]}
        ]);
        compile(&serde_json::to_vec(&definitions).unwrap()).unwrap()
    };
    let runtime = Runtime::new(vec![], catalog("initial")).unwrap();
    let snapshot = || {
        runtime
            .plan_snapshot(["keep", "leaf", "report", "bundle"].into_iter())
            .unwrap()
    };
    let initial = snapshot();
    let (catalog0, graph0, labels0) = convert(&initial.recipes["bundle"]).unwrap();
    let plan0 = nexus_workflow::compile(&graph0, &catalog0).unwrap();
    assert!(!runtime.publish(catalog("initial")).unwrap());
    let mut previous = initial.recipes.clone();
    for label in ["changed", "initial"] {
        assert!(runtime.publish(catalog(label)).unwrap());
        let current = snapshot();
        {
            let guard = runtime.validate_registry(&initial).unwrap();
            assert!(Runtime::validate_recipe(&guard, &initial.recipes["keep"]).is_ok());
            assert_eq!(
                initial.recipes["keep"].revision,
                current.recipes["keep"].revision
            );
            for key in ["leaf", "report", "bundle"] {
                for stale in [&initial.recipes[key], &previous[key]] {
                    assert!(Runtime::validate_recipe(&guard, stale).is_err());
                    assert_ne!(stale.revision, current.recipes[key].revision);
                }
                assert!(Runtime::validate_recipe(&guard, &current.recipes[key]).is_ok());
            }
        }
        let bundle = &current.recipes["bundle"];
        let (contracts, graph, labels) = convert(bundle).unwrap();
        let plan = nexus_workflow::compile(&graph, &contracts).unwrap();
        assert_eq!(plan.revision().as_str(), bundle.revision);
        assert_eq!(labels0.bind(&plan), Err("presentation mismatch"));
        assert_eq!(labels.bind(&plan0), Err("presentation mismatch"));
        assert_eq!(
            labels.bind(&plan).unwrap() == labels0.bind(&plan0).unwrap(),
            label == "initial"
        );
        let receipt = json!(bundle.receipt());
        for key in ["leaf", "report", "keep"] {
            assert_eq!(
                receipt["dependencies"][key]["revision"],
                current.recipes[key].revision
            );
        }
        previous = current.recipes;
    }
}
