use serde::{Deserialize, Serialize};
use std::collections::HashMap;

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct GraphNodeInput {
    pub id: String,
    pub label: String,
    pub kind: String,
    pub status: String,
    pub layer: usize,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct GraphEdgeInput {
    pub from: String,
    pub to: String,
    pub label: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct PositionedNode {
    pub id: String,
    pub label: String,
    pub kind: String,
    pub status: String,
    pub layer: usize,
    pub x: f64,
    pub y: f64,
    pub width: f64,
    pub height: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct PositionedEdge {
    pub from: String,
    pub to: String,
    pub label: String,
    pub x1: f64,
    pub y1: f64,
    pub x2: f64,
    pub y2: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct GraphLayout {
    pub nodes: Vec<PositionedNode>,
    pub edges: Vec<PositionedEdge>,
    pub width: f64,
    pub height: f64,
}

/// Deterministic layered architecture layout engine for Topology Canvas,
/// Project Dependency Graphs, Database ERDs, Agent Graphs, and Workflow DAGs.
pub fn compute_layered_layout(nodes: &[GraphNodeInput], edges: &[GraphEdgeInput]) -> GraphLayout {
    let node_w = 192.0;
    let node_h = 64.0;
    let col_gap = 304.0;
    let row_gap = 104.0;
    let pad_x = 44.0;
    let pad_y = 44.0;

    let mut by_layer: HashMap<usize, Vec<&GraphNodeInput>> = HashMap::new();
    let mut max_layer = 0usize;
    for n in nodes {
        max_layer = max_layer.max(n.layer);
        by_layer.entry(n.layer).or_default().push(n);
    }

    let max_rows = by_layer.values().map(|v| v.len()).max().unwrap_or(1);
    let total_h = (max_rows as f64) * row_gap + pad_y * 2.0;
    let total_w = ((max_layer + 1) as f64) * col_gap + pad_x * 2.0;

    let mut positioned = Vec::with_capacity(nodes.len());
    let mut coord_map: HashMap<String, (f64, f64)> = HashMap::new();

    for layer in 0..=max_layer {
        if let Some(group) = by_layer.get(&layer) {
            let group_h = (group.len() as f64) * row_gap;
            let start_y = (total_h - group_h) / 2.0 + (row_gap - node_h) / 2.0;
            for (idx, n) in group.iter().enumerate() {
                let x = pad_x + (layer as f64) * col_gap;
                let y = start_y + (idx as f64) * row_gap;
                coord_map.insert(n.id.clone(), (x, y));
                positioned.push(PositionedNode {
                    id: n.id.clone(),
                    label: n.label.clone(),
                    kind: n.kind.clone(),
                    status: n.status.clone(),
                    layer: n.layer,
                    x,
                    y,
                    width: node_w,
                    height: node_h,
                });
            }
        }
    }

    let mut pos_edges = Vec::with_capacity(edges.len());
    for e in edges {
        if let (Some(&(fx, fy)), Some(&(tx, ty))) = (coord_map.get(&e.from), coord_map.get(&e.to)) {
            let (x1, x2) = if fx <= tx {
                (fx + node_w, tx)
            } else {
                (fx, tx + node_w)
            };
            pos_edges.push(PositionedEdge {
                from: e.from.clone(),
                to: e.to.clone(),
                label: e.label.clone(),
                x1,
                y1: fy + node_h / 2.0,
                x2,
                y2: ty + node_h / 2.0,
            });
        }
    }

    GraphLayout {
        nodes: positioned,
        edges: pos_edges,
        width: total_w.max(640.0),
        height: total_h.max(320.0),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn lays_out_layered_nodes_without_overlap() {
        let nodes = vec![
            GraphNodeInput {
                id: "fe".into(),
                label: "Leptos WASM".into(),
                kind: "frontend".into(),
                status: "healthy".into(),
                layer: 0,
            },
            GraphNodeInput {
                id: "be".into(),
                label: "Go Backend".into(),
                kind: "backend".into(),
                status: "healthy".into(),
                layer: 1,
            },
            GraphNodeInput {
                id: "db".into(),
                label: "SQLite WAL".into(),
                kind: "database".into(),
                status: "healthy".into(),
                layer: 2,
            },
        ];
        let edges = vec![
            GraphEdgeInput {
                from: "fe".into(),
                to: "be".into(),
                label: "REST/SSE".into(),
            },
            GraphEdgeInput {
                from: "be".into(),
                to: "db".into(),
                label: "SQL".into(),
            },
        ];
        let layout = compute_layered_layout(&nodes, &edges);
        assert_eq!(layout.nodes.len(), 3);
        assert_eq!(layout.edges.len(), 2);
        assert!(layout.nodes[1].x > layout.nodes[0].x);
        assert!(layout.nodes[2].x > layout.nodes[1].x);
    }
}
