package docker

import (
	"context"
	"fmt"

	"github.com/docker/docker/client"
)

type Client interface {
	ContainerStop(ctx context.Context, containerID string) error
	NetworkDisconnect(ctx context.Context, containerID, networkID string) error
	InspectContainer(ctx context.Context, containerID string) (*ContainerState, error)
}

type ContainerState struct {
	ID        string
	Image     string
	State     string
	NetworkIDs []string
}

type RealClient struct {
	cli *client.Client
}

func NewRealClient() (*RealClient, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &RealClient{cli: cli}, nil
}

func (r *RealClient) ContainerStop(ctx context.Context, containerID string) error {
	return r.cli.ContainerStop(ctx, containerID, nil)
}

func (r *RealClient) NetworkDisconnect(ctx context.Context, containerID, networkID string) error {
	return r.cli.NetworkDisconnect(ctx, networkID, containerID, false)
}

func (r *RealClient) InspectContainer(ctx context.Context, containerID string) (*ContainerState, error) {
	inspect, err := r.cli.ContainerInspect(ctx, containerID)
	if err != nil {
		return nil, err
	}

	state := &ContainerState{
		ID:    inspect.ID,
		Image: inspect.Image,
		State: inspect.State.Status,
	}

	for netName := range inspect.NetworkSettings.Networks {
		state.NetworkIDs = append(state.NetworkIDs, netName)
	}

	return state, nil
}

// MockClient for safe testing
type MockClient struct {
	ExpectedDigest string
	NetworkID      string
	ShouldFail     bool
}

func (m *MockClient) ContainerStop(ctx context.Context, containerID string) error {
	if m.ShouldFail {
		return fmt.Errorf("mock failure")
	}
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
	return &ContainerState{
		ID:         containerID,
		Image:      m.ExpectedDigest,
		State:      "running",
		NetworkIDs: []string{m.NetworkID},
	}, nil
}
