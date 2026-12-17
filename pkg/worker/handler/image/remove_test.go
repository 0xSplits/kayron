package image

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func Test_Worker_Handler_Image_selRem(t *testing.T) {
	testCases := []struct {
		pre []types.ImageDetail
		use []string
		rem []types.ImageDetail
	}{
		// Case 000, empty
		{
			pre: nil,
			rem: nil,
		},
		// Case 001, keep all
		{
			pre: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"img-a"}},
			},
			rem: nil,
		},
		// Case 002, keep all
		{
			pre: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"img-a"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"img-b"}},
			},
			rem: nil,
		},
		// Case 003, remove oldest
		{
			pre: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(3, 0)), ImageTags: []string{"newest"}},
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"oldest"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"middle"}},
			},
			rem: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"oldest"}},
			},
		},
		// Case 004, remove max
		{
			pre: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(3, 0)), ImageTags: []string{"t3"}},
				{ImagePushedAt: aws.Time(time.Unix(4, 0)), ImageTags: []string{"t4"}},
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"t1"}},
				{ImagePushedAt: aws.Time(time.Unix(6, 0)), ImageTags: []string{"t6"}},
				{ImagePushedAt: aws.Time(time.Unix(5, 0)), ImageTags: []string{"t5"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
			},
			rem: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"t1"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
				{ImagePushedAt: aws.Time(time.Unix(3, 0)), ImageTags: []string{"t3"}},
			},
		},
		// Case 005, remove and keep exact, no panic
		{
			pre: []types.ImageDetail{
				{ /**************** nil *****************/ ImageTags: []string{"t0"}},
				{ImagePushedAt: aws.Time(time.Unix(4, 0)), ImageTags: []string{"t4"}},
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"t1"}},
				{ImagePushedAt: aws.Time(time.Unix(3, 0)), ImageTags: []string{"t3"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
			},
			rem: []types.ImageDetail{
				{ /**************** nil *****************/ ImageTags: []string{"t0"}},
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"t1"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
			},
		},
		// Case 006, oldest in use
		{
			pre: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(4, 0)), ImageTags: []string{"t4"}},
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"t1"}},
				{ImagePushedAt: aws.Time(time.Unix(3, 0)), ImageTags: []string{"t3"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
			},
			use: []string{"t1"},
			rem: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
			},
		},
		// Case 007, everything old in use
		{
			pre: []types.ImageDetail{
				{ImagePushedAt: aws.Time(time.Unix(1, 0)), ImageTags: []string{"t1"}},
				{ImagePushedAt: aws.Time(time.Unix(2, 0)), ImageTags: []string{"t2"}},
				{ImagePushedAt: aws.Time(time.Unix(3, 0)), ImageTags: []string{"t3"}},
			},
			use: []string{"t1"},
			rem: nil,
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			var rem []types.ImageDetail
			{
				rem = selRem(tc.pre, tc.use, 3, 2) // drop 3 at a time, keep 2 in the list
			}

			{
				opt := []cmp.Option{
					cmpopts.IgnoreUnexported(types.ImageDetail{}),
				}

				if dif := cmp.Diff(tc.rem, rem, opt...); dif != "" {
					t.Fatalf("-expected +actual:\n%s", dif)
				}
			}
		})
	}
}

// Test_Worker_Handler_Image_remove verifies that the images reported by ECS are
// the ones being protected, and that nothing is removed if ECS reports nothing.
func Test_Worker_Handler_Image_remove(t *testing.T) {
	// There are two more images than we want to keep, v0.0.0 being the oldest.

	var pre []types.ImageDetail
	for i := range Keep + 2 {
		pre = append(pre, types.ImageDetail{
			ImagePushedAt: aws.Time(time.Unix(int64(i), 0)),
			ImageTags:     []string{fmt.Sprintf("v0.0.%d", i)},
		})
	}

	testCases := []struct {
		clu string
		tag []string
		err error
	}{
		// Case 000, v0.0.0 is deployed, so only v0.0.1 is removed
		{
			clu: `["foo"]`,
			tag: []string{"v0.0.1"},
		},
		// Case 001, no clusters
		{
			clu: `[]`,
			err: unknownImageUsageError,
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			ser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")

				_, act, _ := strings.Cut(r.Header.Get("X-Amz-Target"), ".")
				switch act {
				case "ListClusters":
					_, _ = io.WriteString(w, `{"clusterArns":`+tc.clu+`}`)
				case "ListServices":
					_, _ = io.WriteString(w, `{"serviceArns":["bar"]}`)
				case "DescribeServices":
					_, _ = io.WriteString(w, `{"services":[{"status":"ACTIVE","deployments":[{"taskDefinition":"baz"}]}]}`)
				case "DescribeTaskDefinition":
					_, _ = io.WriteString(w, `{"taskDefinition":{"containerDefinitions":[{"image":"1234.dkr.ecr.us-west-2.amazonaws.com/specta:v0.0.0"}]}}`)
				default:
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer ser.Close()

			han := &Handler{
				ecs: ecs.NewFromConfig(aws.Config{
					BaseEndpoint: aws.String(ser.URL),
					Credentials:  credentials.NewStaticCredentialsProvider("foo", "bar", ""),
					Region:       "us-west-2",
				}),
				rep: Specta,
			}

			rem, err := han.remove(pre)
			if !errors.Is(err, tc.err) {
				t.Fatal("expected", tc.err, "got", err)
			}

			var tag []string
			for _, x := range rem {
				tag = append(tag, x.ImageTags...)
			}

			if dif := cmp.Diff(tc.tag, tag); dif != "" {
				t.Fatalf("-expected +actual:\n%s", dif)
			}
		})
	}
}
