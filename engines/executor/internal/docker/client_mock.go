package docker

import (
	"context"
	"fmt"
	"sync"
)

// MockClient for safe testing
type MockClient struct {
	ExpectedDigest string
	NetworkID      string
	ShouldFail     bool
	
	mu         sync.Mutex
	stopCounts map[string]int
}

func NewMockClient(digest, networkID string) *MockClient {
	return &MockClient{
		ExpectedDigest: digest,
		NetworkID:      networkID,
		stopCounts:     make(map[string]int),
	}
}

func (m *MockClient) ContainerStop(ctx context.Context, containerID string) error {
	if m.ShouldFail {
		return fmt.Errorf("mock failure")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopCounts[containerID]++
	return nil
}

func (m *MockClient) NetworkDisconnect(ctx context.Context, containerID, networkID string) error {
	if m.ShouldFail {
		return fmt.Errorf("mock failure")
	}
	return nil
}

func (m *MockClient) InspectContainer(ctx context.Context, containerID string) (*ContainerState, error) {
	if m.ShouldFail {
		return nil, fmt.Errorf("mock failure")
	}
	// For OCI Registry Digest simulation, we assume ExpectedDigest is the RepoDigest
	return &ContainerState{
		ID:          containerID,
		ImageID:     "sha256:internal_id", // Different from registry digest
		RepoDigests: []string{m.ExpectedDigest},
		State:       "running",
		NetworkIDs:  []string{m.NetworkID},
	}, nil
}

func (m *MockClient) GetStopCount(containerID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopCounts[containerID]
}
