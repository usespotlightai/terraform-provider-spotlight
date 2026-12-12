package client

import (
	"context"

	"github.com/google/uuid"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client/apigen"
)

type memorySetSource = struct {
	Path       string `json:"path"`
	Repository string `json:"repository"`
}

func memorySetOf(dto apigen.MemorySetResourceResponseDto) MemorySet {
	var source *MemorySetSource
	if dto.Source != nil {
		source = &MemorySetSource{Repository: dto.Source.Repository, Path: dto.Source.Path}
	}

	return MemorySet{
		Meta:     meta(dto.Id, dto.Version, dto.Address, dto.Warnings),
		TeamID:   dto.TeamId,
		Writable: dto.Writable,
		MemorySetInput: MemorySetInput{
			Line:    dto.Line,
			Station: dto.Station,
			Source:  source,
			Files:   dto.Files,
		},
	}
}

func memorySetSourceOf(in *MemorySetSource) *memorySetSource {
	if in == nil {
		return nil
	}

	return &memorySetSource{Repository: in.Repository, Path: in.Path}
}

// CreateMemorySet creates the memory set of a team, a line or a station.
func (c *Client) CreateMemorySet(ctx context.Context, teamID string, in MemorySetInput) (MemorySet, error) {
	resp, err := c.api.CreateMemorySetWithResponse(ctx, teamID,
		&apigen.CreateMemorySetParams{IdempotencyKey: uuid.NewString()},
		apigen.CreateMemorySetJSONRequestBody{Line: in.Line, Station: in.Station, Source: memorySetSourceOf(in.Source), Files: in.Files})
	if err != nil {
		return MemorySet{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON201)

	return memorySetOf(dto), err
}

// ReadMemorySet reads the memory set with an id.
func (c *Client) ReadMemorySet(ctx context.Context, id string) (MemorySet, error) {
	resp, err := c.api.ReadMemorySetWithResponse(ctx, id, &apigen.ReadMemorySetParams{})
	if err != nil {
		return MemorySet{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return memorySetOf(dto), err
}

// UpdateMemorySet writes the memory set over version, the version from the
// last read.
func (c *Client) UpdateMemorySet(ctx context.Context, id string, version int64, in MemorySetInput) (MemorySet, error) {
	resp, err := c.api.UpdateMemorySetWithResponse(ctx, id,
		&apigen.UpdateMemorySetParams{IfMatch: entityTag(version)},
		apigen.UpdateMemorySetJSONRequestBody{Line: in.Line, Station: in.Station, Source: memorySetSourceOf(in.Source), Files: in.Files})
	if err != nil {
		return MemorySet{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return memorySetOf(dto), err
}

// DeleteMemorySet deletes version of the memory set, the version from the
// last read.
func (c *Client) DeleteMemorySet(ctx context.Context, id string, version int64) error {
	resp, err := c.api.DeleteMemorySetWithResponse(ctx, id, &apigen.DeleteMemorySetParams{IfMatch: entityTag(version)})
	if err != nil {
		return err
	}

	return done(resp.HTTPResponse, resp.Body)
}

// ImportMemorySet finds the memory set at an address in a workspace.
func (c *Client) ImportMemorySet(ctx context.Context, workspaceID, address string) (MemorySet, error) {
	resp, err := c.api.ImportMemorySetWithResponse(ctx, workspaceID, &apigen.ImportMemorySetParams{Address: address})
	if err != nil {
		return MemorySet{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)

	return memorySetOf(dto), err
}

// ListMemorySets lists every memory set in a workspace, in address order.
func (c *Client) ListMemorySets(ctx context.Context, workspaceID string) ([]MemorySet, error) {
	resp, err := c.api.ListMemorySetsWithResponse(ctx, workspaceID, &apigen.ListMemorySetsParams{})
	if err != nil {
		return nil, err
	}

	listed, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return nil, err
	}

	out := make([]MemorySet, 0, len(listed.Items))
	for _, each := range listed.Items {
		out = append(out, memorySetOf(each))
	}

	return out, nil
}

// CheckMemorySet finds what an apply of a memory set in a team refuses and
// what it warns about. It writes nothing.
func (c *Client) CheckMemorySet(ctx context.Context, teamID string, in MemorySetInput) (MemorySetCheck, error) {
	resp, err := c.api.CheckMemorySetWithResponse(ctx, teamID, &apigen.CheckMemorySetParams{},
		apigen.CheckMemorySetJSONRequestBody{Line: in.Line, Station: in.Station, Source: memorySetSourceOf(in.Source), Files: in.Files})
	if err != nil {
		return MemorySetCheck{}, err
	}

	dto, err := answered(resp.HTTPResponse, resp.Body, resp.JSON200)
	if err != nil {
		return MemorySetCheck{}, err
	}

	return MemorySetCheck{Problems: fieldErrors(dto.Problems), Warnings: fieldErrors(dto.Warnings)}, nil
}
