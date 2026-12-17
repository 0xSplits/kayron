package image

import (
	"errors"
	"fmt"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/google/go-cmp/cmp"
)

func Test_Worker_Handler_Image_repTag(t *testing.T) {
	testCases := []struct {
		ima string
		tag string
		err error
	}{
		// Case 000, release tag
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/specta:v0.3.4",
			tag: "v0.3.4",
		},
		// Case 001, commit sha
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/specta:f2d110661ef416fb04e47ce08ecbe1515f85faca",
			tag: "f2d110661ef416fb04e47ce08ecbe1515f85faca",
		},
		// Case 002, different repository
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/alloy:v0.3.4",
			tag: "",
		},
		// Case 003, different repository with the same suffix
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/other/specta:v0.3.4",
			tag: "",
		},
		// Case 004, no tag
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/specta",
			err: unknownImageUsageError,
		},
		// Case 005, digest only
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/specta@sha256:12f448f0e7e9712dea877d9358065f88ed9910a9e95a630a2e335e9cf04bd5fe",
			err: unknownImageUsageError,
		},
		// Case 006, different repository, no tag
		{
			ima: "1234.dkr.ecr.us-west-2.amazonaws.com/alloy",
			tag: "",
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			tag, err := repTag(tc.ima, "specta")
			if !errors.Is(err, tc.err) {
				t.Fatal("expected", tc.err, "got", err)
			}

			if tag != tc.tag {
				t.Fatal("expected", tc.tag, "got", tag)
			}
		})
	}
}

func Test_Worker_Handler_Image_tasDef(t *testing.T) {
	testCases := []struct {
		out *ecs.DescribeServicesOutput
		def []string
		err error
	}{
		// Case 000, active service, ongoing rollout
		{
			out: &ecs.DescribeServicesOutput{
				Services: []types.Service{
					{
						Status: aws.String("ACTIVE"),
						Deployments: []types.Deployment{
							{TaskDefinition: aws.String("new")},
							{TaskDefinition: aws.String("old")},
						},
					},
				},
			},
			def: []string{"new", "old"},
		},
		// Case 001, draining services still run, inactive services do not
		{
			out: &ecs.DescribeServicesOutput{
				Services: []types.Service{
					{Status: aws.String("DRAINING"), Deployments: []types.Deployment{{TaskDefinition: aws.String("a")}}},
					{Status: aws.String("INACTIVE"), Deployments: []types.Deployment{{TaskDefinition: aws.String("b")}}},
				},
			},
			def: []string{"a"},
		},
		// Case 002, deleted service
		{
			out: &ecs.DescribeServicesOutput{
				Failures: []types.Failure{{Reason: aws.String("MISSING")}},
				Services: []types.Service{
					{Status: aws.String("ACTIVE"), Deployments: []types.Deployment{{TaskDefinition: aws.String("a")}}},
				},
			},
			def: []string{"a"},
		},
		// Case 003, unknown failure
		{
			out: &ecs.DescribeServicesOutput{
				Failures: []types.Failure{{Reason: aws.String("ACCESS_DENIED")}},
			},
			err: unknownImageUsageError,
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			def, err := tasDef(tc.out)
			if !errors.Is(err, tc.err) {
				t.Fatal("expected", tc.err, "got", err)
			}

			if dif := cmp.Diff(tc.def, def); dif != "" {
				t.Fatalf("-expected +actual:\n%s", dif)
			}
		})
	}
}
