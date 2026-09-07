import re

with open("engines/correlation/pkg/approvals/service.go", "r") as f:
    content = f.read()

content = content.replace("pkgevents.EventTypeIncidentResolved", '"INCIDENT_RESOLVED"')
content = content.replace("func publishEvent(nc *nats.Conn, evt pkgevents.Event)", "func publishEvent(nc *nats.Conn, evt *pkgevents.Event)")

with open("engines/correlation/pkg/approvals/service.go", "w") as f:
    f.write(content)
