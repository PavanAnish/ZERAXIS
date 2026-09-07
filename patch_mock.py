import re

with open("engines/executor/internal/docker/client_mock.go", "r") as f:
    content = f.read()

old_net_disc = """// NetworkDisconnect returns ContainerStopErr when set, otherwise succeeds.
func (m *MockClient) NetworkDisconnect(ctx context.Context, containerID, networkID string) error {
	if m.ContainerStopErr != nil {
		return m.ContainerStopErr
	}
	return nil
}"""

new_net_disc = """// NetworkDisconnect returns ContainerStopErr when set, otherwise succeeds.
func (m *MockClient) NetworkDisconnect(ctx context.Context, containerID, networkID string) error {
	if m.ContainerStopPanic {
		panic("MOCK PANIC: Crash during mutation")
	}
	if m.ContainerStopErr != nil {
		return m.ContainerStopErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.NetworkID == networkID {
		m.NetworkID = ""
	}
	return nil
}"""

old_inspect = """	return &ContainerState{
		ID:          containerID,
		ImageID:     "sha256:internal_id_not_registry_digest",
		RepoDigests: []string{repoDigest},
		State:       m.ContainerState,
		NetworkIDs:  []string{m.NetworkID},
	}, nil"""

new_inspect = """	var netIDs []string
	if m.NetworkID != "" {
		netIDs = []string{m.NetworkID}
	}
	return &ContainerState{
		ID:          containerID,
		ImageID:     "sha256:internal_id_not_registry_digest",
		RepoDigests: []string{repoDigest},
		State:       m.ContainerState,
		NetworkIDs:  netIDs,
	}, nil"""

content = content.replace(old_net_disc, new_net_disc)
content = content.replace(old_inspect, new_inspect)

with open("engines/executor/internal/docker/client_mock.go", "w") as f:
    f.write(content)
