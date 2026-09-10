import re

def fix_lineage(filepath):
    with open(filepath, "r") as f:
        content = f.read()

    # For setupLineage
    content = re.sub(
        r'\'HIGH\', \'asset-1\', \'container-1\', \'digest-1\', \'test reason\', \'{}\'\)',
        r'\'HIGH\', \'asset-1\', \'container-1\', \'digest-1\', \'test reason\', \'{}\', \'v1\')',
        content
    )
    content = re.sub(
        r'target_container_id, target_image_digest, reason, evidence\)',
        r'target_container_id, target_image_digest, reason, evidence, model_version)',
        content
    )

    with open(filepath, "w") as f:
        f.write(content)

fix_lineage("engines/correlation/pkg/approvals/resolve_investigation_test.go")
fix_lineage("engines/correlation/pkg/approvals/service_test.go")
