package client

import (
	"context"

	"github.com/google/uuid"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client/apigen"
)

func teamJudgeOf(dto apigen.TeamJudgeResourceResponseDto) TeamJudge {
	return TeamJudge{
		Meta:   meta(dto.Id, dto.Version, dto.Address, dto.Warnings),
		TeamID: dto.TeamId,
		TeamJudgeInput: TeamJudgeInput{
			Harness: dto.Harness,
			Profile: dto.Profile,
			Model:   dto.Model,
			Effort:  string(dto.Effort),
		},
	}
}

// CreateTeamJudge sets the replay judge of a team. A team has at most one.
func (c *Client) CreateTeamJudge(ctx context.Context, teamID string, in TeamJudgeInput) (TeamJudge, error) {
	resp, err := c.api.CreateTeamJudgeWithResponse(ctx, teamID,
		&apigen.CreateTeamJudgeParams{IdempotencyKey: uuid.NewString()},
		apigen.CreateTeamJudgeJSONRequestBody{Harness: in.Harness, Profile: in.Profile, Model: in.Model, Effort: apigen.CreateTeamJudgeJSONBodyEffort(in.Effort)})
	if err != nil {
		return TeamJudge{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON201)

	return teamJudgeOf(dto), err
}

// ReadTeamJudge reads the team judge with an id.
func (c *Client) ReadTeamJudge(ctx context.Context, id string) (TeamJudge, error) {
	resp, err := c.api.ReadTeamJudgeWithResponse(ctx, id, &apigen.ReadTeamJudgeParams{})
	if err != nil {
		return TeamJudge{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return teamJudgeOf(dto), err
}

// UpdateTeamJudge writes the team judge over version, the version from the
// last read.
func (c *Client) UpdateTeamJudge(ctx context.Context, id string, version int64, in TeamJudgeInput) (TeamJudge, error) {
	resp, err := c.api.UpdateTeamJudgeWithResponse(ctx, id,
		&apigen.UpdateTeamJudgeParams{IfMatch: entityTag(version)},
		apigen.UpdateTeamJudgeJSONRequestBody{Harness: in.Harness, Profile: in.Profile, Model: in.Model, Effort: apigen.UpdateTeamJudgeJSONBodyEffort(in.Effort)})
	if err != nil {
		return TeamJudge{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return teamJudgeOf(dto), err
}

// DeleteTeamJudge deletes version of the team judge, the version from the
// last read.
func (c *Client) DeleteTeamJudge(ctx context.Context, id string, version int64) error {
	resp, err := c.api.DeleteTeamJudgeWithResponse(ctx, id, &apigen.DeleteTeamJudgeParams{IfMatch: entityTag(version)})
	if err != nil {
		return err
	}

	return done(resp.HTTPResponse, resp.Body)
}

// ImportTeamJudge finds the team judge at an address, the team key, in a
// workspace.
func (c *Client) ImportTeamJudge(ctx context.Context, workspaceID, address string) (TeamJudge, error) {
	resp, err := c.api.ImportTeamJudgeWithResponse(ctx, workspaceID, &apigen.ImportTeamJudgeParams{Address: address})
	if err != nil {
		return TeamJudge{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return teamJudgeOf(dto), err
}

// ListTeamJudges lists every team judge in a workspace, in address order.
func (c *Client) ListTeamJudges(ctx context.Context, workspaceID string) ([]TeamJudge, error) {
	resp, err := c.api.ListTeamJudgesWithResponse(ctx, workspaceID, &apigen.ListTeamJudgesParams{})
	if err != nil {
		return nil, err
	}

	listed, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return nil, err
	}

	out := make([]TeamJudge, 0, len(listed.Items))
	for _, each := range listed.Items {
		out = append(out, teamJudgeOf(each))
	}

	return out, nil
}
