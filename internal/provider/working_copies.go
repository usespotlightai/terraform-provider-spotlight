package provider

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/usespotlightai/terraform-provider-spotlight/internal/client"
)

var (
	workingCopyStoreName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,511}$`)
	workingCopySnapshot  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// workingCopyStore is the store that working copies live in, as a line or
// the workspace names it.
type workingCopyStore struct {
	Store types.String `tfsdk:"store"`
}

// hostWorkingCopies is the store that the hosts of a pool or trust keep
// working copies in, and the snapshot that new working copies start from.
type hostWorkingCopies struct {
	Store types.String `tfsdk:"store"`
	Base  types.String `tfsdk:"base"`
}

func storeNameAttribute(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: description,
		Validators: []validator.String{
			stringvalidator.RegexMatches(workingCopyStoreName, "must name the store the hosts' working copy hook reaches, such as s3://team-a: at most 512 letters, digits and . _ : / @ + -, starting with a letter or digit"),
		},
	}
}

func workingCopyStoreAttribute(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:            true,
		MarkdownDescription: description,
		Attributes: map[string]schema.Attribute{
			"store": storeNameAttribute("The store, as the `working_copies` of a `spotlight_runner_pool` or `spotlight_runner_trust` names it, such as `pando-eu`."),
		},
	}
}

func hostWorkingCopiesAttribute(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:            true,
		MarkdownDescription: description,
		Attributes: map[string]schema.Attribute{
			"store": storeNameAttribute("The store that the working copy hook of each host keeps working copies in, such as `pando-eu`. " +
				"Spotlight does not read it: any pool or trust with the same store restores the working copies that another one saved. The hook holds what the store needs to be reached; Spotlight never does."),
			"base": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "The snapshot that a new working copy starts from, such as a workspace with its repositories cloned and set up. " +
					"Left out, the hook starts a new working copy as it sees fit, such as an empty disk.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(workingCopySnapshot, "must be the name of a snapshot: 1 to 128 letters, digits, dots, dashes or underscores, starting with a letter or digit"),
				},
			},
		},
	}
}

func workingCopyStoreIn(plan *workingCopyStore) *client.WorkingCopyStore {
	if plan == nil {
		return nil
	}

	return &client.WorkingCopyStore{Store: plan.Store.ValueString()}
}

func workingCopyStoreOf(read *client.WorkingCopyStore) *workingCopyStore {
	if read == nil {
		return nil
	}

	return &workingCopyStore{Store: types.StringValue(read.Store)}
}

func hostWorkingCopiesIn(plan *hostWorkingCopies) *client.HostWorkingCopies {
	if plan == nil {
		return nil
	}

	return &client.HostWorkingCopies{Store: plan.Store.ValueString(), Base: plan.Base.ValueStringPointer()}
}

func hostWorkingCopiesOf(read *client.HostWorkingCopies) *hostWorkingCopies {
	if read == nil {
		return nil
	}

	return &hostWorkingCopies{Store: types.StringValue(read.Store), Base: types.StringPointerValue(read.Base)}
}
