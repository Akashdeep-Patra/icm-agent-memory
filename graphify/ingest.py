"""Custom ingestion for icm-agent-memory project.

Extends Graphify default ingestion to include:
- Markdown CONTEXT.md files from ICM folders
- Documentation PDFs if present
- Project-specific parsing rules
"""

import os
import json
from pathlib import Path


def custom_ingest(base_path="."):
    """Run custom ingestion on top of Graphify default behavior.
    
    Adds ICM CONTEXT.md files and project docs to the knowledge graph.
    """
    base = Path(base_path).resolve()
    graphify_out = base / "graphify-out"
    graphify_out.mkdir(parents=True, exist_ok=True)
    
    # Collect CONTEXT.md files from ICM folders
    context_docs = []
    icm_folders = base / "icm"
    if icm_folders.exists():
        for folder in sorted(icm_folders.iterdir()):
            if folder.is_dir():
                context_file = folder / "CONTEXT.md"
                if context_file.exists():
                    with open(context_file, "r", encoding="utf-8") as f:
                        content = f.read()
                    context_docs.append({
                        "path": str(context_file),
                        "content": content,
                        "icm_stage": folder.name,
                        "type": "icm-context"
                    })
    
    # Collect any PDF docs
    pdf_docs = []
    for root, dirs, files in os.walk(base):
        for f in files:
            if f.endswith(".pdf"):
                pdf_path = Path(root) / f
                pdf_docs.append({
                    "path": str(pdf_path),
                    "type": "pdf-doc"
                })
    
    # Write combined context index
    index = {
        "icm_contexts": context_docs,
        "pdf_documents": pdf_docs,
        "generated": __import__("datetime").datetime.now().isoformat()
    }
    
    with open(graphify_out / "icm-context-index.json", "w", encoding="utf-8") as f:
        json.dump(index, f, indent=2, ensure_ascii=False)
    
    return index


if __name__ == "__main__":
    result = custom_ingest()
    print(f"Custom ingestion complete: {len(result['icm_contexts'])} ICM contexts, "
          f"{len(result['pdf_documents'])} PDFs")