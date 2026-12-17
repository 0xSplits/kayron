package loader

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/0xSplits/kayron/pkg/hash"
	"github.com/0xSplits/kayron/pkg/release/schema"
	"github.com/0xSplits/kayron/pkg/release/schema/release"
	"github.com/0xSplits/kayron/pkg/release/schema/release/deploy"
	"github.com/0xSplits/kayron/pkg/release/schema/release/docker"
	"github.com/0xSplits/kayron/pkg/release/schema/release/github"
	"github.com/0xSplits/kayron/pkg/release/schema/release/labels"
	"github.com/0xSplits/kayron/pkg/release/schema/release/provider"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/spf13/afero"
	"github.com/xh3b4sd/tracer"
)

// Test_Loader ensures that release definitions can be loaded properly,
// according to the underlying file system.
func Test_Loader(t *testing.T) {
	testCases := []struct {
		roo string
		wht []string
		sch schema.Schema
		err error
	}{
		// Case 000, no config
		{
			roo: ".",
			wht: nil,
			sch: schema.Schema{},
			err: nil,
		},
		// Case 001, root folder
		{
			roo: ".",
			wht: nil,
			sch: schema.Schema{
				Release: release.Slice{
					{
						Github:   github.String("infrastructure"),
						Provider: provider.String("cloudformation"),
						Deploy: deploy.Struct{
							Release: "v1.13.0",
						},
						Labels: labels.Struct{
							Source: "testdata/case.001/infrastructure/infrastructure.yaml",
						},
					},
					{
						Docker: docker.String("alloy"),
						Github: github.String("alloy"),
						Deploy: deploy.Struct{
							Auto: true,
						},
						Labels: labels.Struct{
							Source: "testdata/case.001/service/auto.yaml",
						},
					},
					{
						Docker: docker.String("splits"),
						Github: github.String("server"),
						Labels: labels.Struct{
							Source: "testdata/case.001/service/foobar.yaml",
						},
					},
					{
						Docker: docker.String("kayron"),
						Github: github.String("kayron"),
						Deploy: deploy.Struct{
							Release: "v1.8.2",
						},
						Labels: labels.Struct{
							Source: "testdata/case.001/service/kayron.yaml",
						},
					},
					{
						Docker: docker.String("server"),
						Github: github.String("server"),
						Deploy: deploy.Struct{
							Branch: "feature",
						},
						Labels: labels.Struct{
							Source: "testdata/case.001/service/server.yaml",
						},
					},
					{
						Docker: docker.String("specta"),
						Github: github.String("specta"),
						Deploy: deploy.Struct{
							Suspend: true,
						},
						Labels: labels.Struct{
							Source: "testdata/case.001/service/specta.yaml",
						},
					},
				},
			},
			err: nil,
		},
		// Case 002, folder name is "foo"
		{
			roo: ".",
			wht: nil,
			sch: schema.Schema{
				Release: release.Slice{
					{
						Docker: docker.String("splits"),
						Github: github.String("server"),
						Labels: labels.Struct{
							Source: "testdata/case.002/bar/foobar.yaml",
						},
					},
					{
						Docker: docker.String("server"),
						Github: github.String("server"),
						Deploy: deploy.Struct{
							Branch: "feature",
						},
						Labels: labels.Struct{
							Source: "testdata/case.002/bar/testing.yaml",
						},
					},
					{
						Docker: docker.String("kayron"),
						Github: github.String("kayron"),
						Deploy: deploy.Struct{
							Release: "v1.8.2",
						},
						Labels: labels.Struct{
							Source: "testdata/case.002/baz/kayron.yaml",
						},
					},
					{
						Docker: docker.String("specta"),
						Github: github.String("specta"),
						Deploy: deploy.Struct{
							Suspend: true,
						},
						Labels: labels.Struct{
							Source: "testdata/case.002/baz/specta.yaml",
						},
					},
					{
						Github:   github.String("infrastructure"),
						Provider: provider.String("cloudformation"),
						Deploy: deploy.Struct{
							Release: "v1.13.0",
						},
						Labels: labels.Struct{
							Source: "testdata/case.002/foo/infrastructure.yaml",
						},
					},
				},
			},
			err: nil,
		},
		// Case 003, folder "environment" does not exist
		{
			roo: "./environment",
			wht: nil,
			sch: schema.Schema{},
			err: fs.ErrNotExist,
		},
		// Case 004, with whitelist
		{
			roo: ".",
			wht: []string{
				"./infrastructure/",
				"./service/",
			},
			sch: schema.Schema{
				Release: release.Slice{
					{
						Github:   github.String("infrastructure"),
						Provider: provider.String("cloudformation"),
						Deploy: deploy.Struct{
							Release: "v1.13.0",
						},
						Labels: labels.Struct{
							Source: "testdata/case.004/infrastructure/infrastructure.yaml",
						},
					},
					{
						Docker: docker.String("splits"),
						Github: github.String("server"),
						Labels: labels.Struct{
							Source: "testdata/case.004/service/foobar.yaml",
						},
					},
					{
						Docker: docker.String("kayron"),
						Github: github.String("kayron"),
						Deploy: deploy.Struct{
							Release: "v1.8.2",
						},
						Labels: labels.Struct{
							Source: "testdata/case.004/service/kayron.yaml",
						},
					},
					{
						Docker: docker.String("server"),
						Github: github.String("server"),
						Deploy: deploy.Struct{
							Branch: "feature",
						},
						Labels: labels.Struct{
							Source: "testdata/case.004/service/server.yaml",
						},
					},
					{
						Docker: docker.String("specta"),
						Github: github.String("specta"),
						Deploy: deploy.Struct{
							Suspend: true,
						},
						Labels: labels.Struct{
							Source: "testdata/case.004/service/specta.yaml",
						},
					},
				},
			},
			err: nil,
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			var err error

			var fil afero.Fs
			{
				fil = afero.NewReadOnlyFs(afero.NewOsFs())
			}

			var roo string
			{
				roo = filepath.Join("testdata", fmt.Sprintf("case.%03d", i), tc.roo)
			}

			for j := range tc.wht {
				tc.wht[j] = filepath.Join("testdata", fmt.Sprintf("case.%03d", i), tc.wht[j])
			}

			var sch schema.Schema
			{
				sch, err = Loader(fil, roo, tc.wht...)
				if !errors.Is(err, tc.err) {
					t.Fatalf("expected %#v got %s", tc.err, tracer.Json(err))
				}
			}

			var opt []cmp.Option
			{
				opt = []cmp.Option{
					cmpopts.IgnoreUnexported(hash.Hash{}),
				}
			}

			if dif := cmp.Diff(tc.sch, sch, opt...); dif != "" {
				t.Fatalf("-expected +actual:\n%s", dif)
			}
		})
	}
}
