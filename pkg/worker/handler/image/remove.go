package image

import (
	"slices"
	"sort"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/xh3b4sd/tracer"
)

// remove selects the images to clean up. Images that are still deployed are never
// selected, regardless of their age, because ECS has to pull those images again
// whenever it replaces a container. Note that all environments share the same
// registry, so we have to consider all of them. If we fail to figure out what is
// deployed, then we do not delete anything.
func (h *Handler) remove(pre []types.ImageDetail) ([]types.ImageDetail, error) {
	use, err := h.inUse()
	if err != nil {
		return nil, tracer.Mask(err)
	}

	return selRem(pre, use, Drop, Keep), nil
}

// selRem returns those image details that are supposed to be cleaned up, based
// on the given drop and keep parameters. Images having a tag in use are never
// returned. The returned list of image details is either nil, or sorted by push
// timestamp.
func selRem(pre []types.ImageDetail, use []string, dro int, kee int) []types.ImageDetail {
	var fil []types.ImageDetail
	for _, x := range pre {
		if !slices.Contains(use, slcStr(x.ImageTags)) { // h.witPre must guarantee exactly 1 image tag
			fil = append(fil, x)
		}
	}

	// sort by oldest first, h.witPre must guarantee a non nil push timestamp

	sort.Slice(fil, func(i, j int) bool {
		return aws.ToTime(fil[i].ImagePushedAt).Before(aws.ToTime(fil[j].ImagePushedAt))
	})

	var num int
	{
		num = min(dro, max(0, len(fil)-kee))
	}

	// If there is nothing to do, return nil early.

	if num == 0 {
		return nil
	}

	var rem []types.ImageDetail
	{
		rem = fil[:num]
	}

	return rem
}

func min(a, b int) int {
	if a < b {
		return a
	}

	return b
}
