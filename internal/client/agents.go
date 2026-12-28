package client

import (
	"context"

	"github.com/google/uuid"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client/apigen"
)

func agentOf(dto apigen.AgentResourceResponseDto) Agent {
	routines := make([]AgentRoutine, 0, len(dto.Routines))
	for _, each := range dto.Routines {
		routines = append(routines, AgentRoutine{
			Key:         each.Key,
			Cron:        each.Cron,
			Timezone:    each.Timezone,
			On:          each.On,
			Match:       orNoEntries(each.Match),
			Instruction: each.Instruction,
		})
	}

	return Agent{
		Meta:      meta(dto.Id, dto.Version, dto.Address, dto.Warnings),
		TeamID:    dto.TeamId,
		ManagedBy: string(dto.ManagedBy),
		AgentInput: AgentInput{
			Key:            dto.Key,
			Name:           dto.Name,
			Role:           dto.Role,
			Avatar:         &AgentAvatar{Shape: string(dto.Avatar.Shape), Color: string(dto.Avatar.Color)},
			Prompt:         dto.Prompt,
			Harness:        dto.Harness,
			Model:          dto.Model,
			Effort:         dto.Effort,
			Repositories:   dto.Repositories,
			Tools:          orNone(dto.Tools),
			Tasks:          &AgentTasks{Lines: orNone(dto.Tasks.Lines), File: string(dto.Tasks.File), MaxOpen: int64(dto.Tasks.MaxOpen)},
			MonthlyCeiling: int64(dto.MonthlyCeiling),
			Routines:       routines,
		},
	}
}

// CreateAgent creates an agent in a team.
func (c *Client) CreateAgent(ctx context.Context, teamID string, in AgentInput) (Agent, error) {
	body, err := jsonBody(in)
	if err != nil {
		return Agent{}, err
	}

	resp, err := c.api.CreateAgentWithBodyWithResponse(ctx, teamID,
		&apigen.CreateAgentParams{IdempotencyKey: uuid.NewString()}, jsonContent, body)
	if err != nil {
		return Agent{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON201)

	return agentOf(dto), err
}

// ReadAgent reads the agent with an id.
func (c *Client) ReadAgent(ctx context.Context, id string) (Agent, error) {
	resp, err := c.api.ReadAgentWithResponse(ctx, id, &apigen.ReadAgentParams{})
	if err != nil {
		return Agent{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return agentOf(dto), err
}

// UpdateAgent writes the agent over version, the version
// from the last read.
func (c *Client) UpdateAgent(ctx context.Context, id string, version int64, in AgentInput) (Agent, error) {
	body, err := jsonBody(in)
	if err != nil {
		return Agent{}, err
	}

	resp, err := c.api.UpdateAgentWithBodyWithResponse(ctx, id,
		&apigen.UpdateAgentParams{IfMatch: entityTag(version)}, jsonContent, body)
	if err != nil {
		return Agent{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return agentOf(dto), err
}

// DeleteAgent deletes version of the agent, the version
// from the last read.
func (c *Client) DeleteAgent(ctx context.Context, id string, version int64) error {
	resp, err := c.api.DeleteAgentWithResponse(ctx, id, &apigen.DeleteAgentParams{IfMatch: entityTag(version)})
	if err != nil {
		return err
	}

	return done(resp.HTTPResponse, resp.Body)
}

// ImportAgent finds the agent at an address in a workspace.
func (c *Client) ImportAgent(ctx context.Context, workspaceID, address string) (Agent, error) {
	resp, err := c.api.ImportAgentWithResponse(ctx, workspaceID, &apigen.ImportAgentParams{Address: address})
	if err != nil {
		return Agent{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return agentOf(dto), err
}

// ListAgents lists every agent in a workspace, in address order.
func (c *Client) ListAgents(ctx context.Context, workspaceID string) ([]Agent, error) {
	resp, err := c.api.ListAgentsWithResponse(ctx, workspaceID, &apigen.ListAgentsParams{})
	if err != nil {
		return nil, err
	}

	listed, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return nil, err
	}

	out := make([]Agent, 0, len(listed.Items))
	for _, each := range listed.Items {
		out = append(out, agentOf(each))
	}

	return out, nil
}
