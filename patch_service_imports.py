import re

with open("engines/correlation/pkg/approvals/service.go", "r") as f:
    content = f.read()

# Add imports
if '"time"' not in content:
    content = content.replace('import (', 'import (\n\t"time"', 1)
if '"encoding/json"' not in content:
    content = content.replace('import (', 'import (\n\t"encoding/json"', 1)
if '"github.com/pavanvanish/zeraxis/pkg/events"' not in content:
    content = content.replace('import (', 'import (\n\tpkgevents "github.com/pavanvanish/zeraxis/pkg/events"', 1)

# Fix publisher
content = content.replace("s.publisher.Publish(ctx, evt)", "publishEvent(s.nc, evt)")

publish_func = """
func publishEvent(nc *nats.Conn, evt pkgevents.Event) {
	if nc == nil {
		return
	}
	b, _ := json.Marshal(evt)
	nc.Publish(evt.Subject, b)
}
"""
if "func publishEvent" not in content:
    content += publish_func

with open("engines/correlation/pkg/approvals/service.go", "w") as f:
    f.write(content)
