package image

import (
	"context"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/distribution/reference"
	"github.com/xh3b4sd/tracer"
)

// inUse returns the image tags of this handler's repository that are referenced
// by any deployment of any ECS service, across all environments. This includes
// preview deployments, and the old version during an ongoing rollout.
func (h *Handler) inUse() ([]string, error) {
	var err error

	var def []string
	{
		def, err = h.taskDefinitions()
		if err != nil {
			return nil, tracer.Mask(err)
		}
	}

	// Kayron itself is running in ECS. Not finding anything means that we cannot
	// trust the result.

	if len(def) == 0 {
		return nil, tracer.Mask(unknownImageUsageError, tracer.Context{Key: "reason", Value: "no ECS services found"})
	}

	var use []string
	for _, x := range def {
		out, err := h.ecs.DescribeTaskDefinition(context.Background(), &ecs.DescribeTaskDefinitionInput{
			TaskDefinition: aws.String(x),
		})
		if err != nil {
			return nil, tracer.Mask(err)
		}

		for _, y := range out.TaskDefinition.ContainerDefinitions {
			tag, err := repTag(aws.ToString(y.Image), string(h.rep))
			if err != nil {
				return nil, tracer.Mask(err)
			}

			if tag != "" {
				use = append(use, tag)
			}
		}
	}

	return use, nil
}

// taskDefinitions returns the unique task definition ARNs of all ECS services in
// all clusters. We do not filter by resource tags here, so that services without
// tags are protected too.
func (h *Handler) taskDefinitions() ([]string, error) {
	var def []string

	clu := ecs.NewListClustersPaginator(h.ecs, &ecs.ListClustersInput{})
	for clu.HasMorePages() {
		c, err := clu.NextPage(context.Background())
		if err != nil {
			return nil, tracer.Mask(err)
		}

		for _, x := range c.ClusterArns {
			// The default page size of 10 is also the maximum amount of services that
			// can be described at once.

			ser := ecs.NewListServicesPaginator(h.ecs, &ecs.ListServicesInput{Cluster: aws.String(x)})
			for ser.HasMorePages() {
				s, err := ser.NextPage(context.Background())
				if err != nil {
					return nil, tracer.Mask(err)
				}

				if len(s.ServiceArns) == 0 {
					continue
				}

				out, err := h.ecs.DescribeServices(context.Background(), &ecs.DescribeServicesInput{
					Cluster:  aws.String(x),
					Services: s.ServiceArns,
				})
				if err != nil {
					return nil, tracer.Mask(err)
				}

				d, err := tasDef(out)
				if err != nil {
					return nil, tracer.Mask(err)
				}

				{
					def = append(def, d...)
				}
			}
		}
	}

	{
		slices.Sort(def)
	}

	return slices.Compact(def), nil
}

// tasDef returns the task definition ARNs of all deployments of the given
// services, including those that are still being rolled out or replaced.
func tasDef(out *ecs.DescribeServicesOutput) ([]string, error) {
	// Services may be deleted between listing and describing them. Those do not use
	// any image anymore. Any other failure means that we do not know what is
	// deployed.

	for _, x := range out.Failures {
		if aws.ToString(x.Reason) != "MISSING" {
			return nil, tracer.Mask(unknownImageUsageError,
				tracer.Context{Key: "reason", Value: aws.ToString(x.Reason)},
				tracer.Context{Key: "service", Value: aws.ToString(x.Arn)},
			)
		}
	}

	var def []string
	for _, x := range out.Services {
		if aws.ToString(x.Status) == "INACTIVE" {
			continue
		}

		for _, y := range x.Deployments {
			def = append(def, aws.ToString(y.TaskDefinition))
		}
	}

	return def, nil
}

// repTag returns the tag of the given container image, or an empty string if the
// image does not belong to the given repository. Images of the given repository
// must have a tag, because we could not protect them otherwise.
func repTag(ima string, rep string) (string, error) {
	ref, err := reference.ParseNormalizedNamed(ima)
	if err != nil {
		return "", tracer.Mask(err, tracer.Context{Key: "image", Value: ima})
	}

	if reference.Path(ref) != rep {
		return "", nil
	}

	tag, typ := ref.(reference.Tagged)
	if !typ {
		return "", tracer.Mask(unknownImageUsageError,
			tracer.Context{Key: "reason", Value: "image has no tag"},
			tracer.Context{Key: "image", Value: ima},
		)
	}

	return tag.Tag(), nil
}
