package github

import (
	"context"
	"strings"

	"github.com/grafana/github-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/pkg/errors"
	"github.com/shurcooL/githubv4"
)

// QueryListPackages is the GraphQL query for listing GitHub packages
//
//	{
//	  repository(name: "grafana", owner: "grafana") {
//	    packages(names: "", packageType: "", first: 10) {
//	      nodes {
//	        id
//	        name
//	        packageType
//	        statistics {
//	          downloadsTotalCount
//	        }
//	        versions(first: 10) {
//	          nodes {
//	            preRelease
//	            platform
//	            version
//	            statistics {
//	              downloadsTotalCount
//	            }
//	          }
//	          pageInfo {
//	            hasNextPage
//	            endCursor
//	          }
//	        }
//	      }
//	      totalCount
//	      pageInfo {
//	        endCursor
//	        hasNextPage
//	      }
//	    }
//	  }
//	}
type QueryListPackages struct {
	Repository struct {
		Packages struct {
			Nodes []struct {
				ID          githubv4.ID
				Name        string
				PackageType githubv4.PackageType
				Statistics  PackageStatistics
				Versions    packageVersionConnection `graphql:"versions(first: 100, after: $versionsCursor)"`
			}
			PageInfo models.PageInfo
		} `graphql:"packages(names: $names, packageType: $packageType, first: 100, after: $cursor)"`
	} `graphql:"repository(name: $name, owner: $owner)"`
}

type packageVersionConnection struct {
	Nodes    []PackageVersion
	PageInfo models.PageInfo
}

// queryPackageVersionsPage reads further versions of a single package.
type queryPackageVersionsPage struct {
	Node struct {
		Package struct {
			Versions packageVersionConnection `graphql:"versions(first: 100, after: $versionsCursor)"`
		} `graphql:"... on Package"`
	} `graphql:"node(id: $id)"`
}

// PackageStatistics is a common object used in package versions and packages themselves
type PackageStatistics struct {
	DownloadsTotalCount int64
}

// PackageVersion is the version of a package. A package can have several versions.
type PackageVersion struct {
	PreRelease bool
	Platform   string
	Version    string
	Statistics PackageStatistics
}

// Package represents a GitHub Package
type Package struct {
	Name        string
	PackageType githubv4.PackageType
	Statistics  PackageStatistics
	Versions    []PackageVersion
}

// Packages is a list of GitHub packages
type Packages []Package

// Frames converts a list of Packages to a Grafana Data Frame
func (p Packages) Frames() data.Frames {
	frame := data.NewFrame(
		"packages",
		data.NewField("name", nil, []string{}),
		data.NewField("platform", nil, []string{}),
		data.NewField("version", nil, []string{}),
		data.NewField("type", nil, []string{}),
		data.NewField("prerelease", nil, []bool{}),
		data.NewField("downloads", nil, []int64{}),
	)

	for _, pkg := range p {
		for _, version := range pkg.Versions {
			frame.AppendRow(
				pkg.Name,
				version.Platform,
				version.Version,
				string(pkg.PackageType),
				version.PreRelease,
				version.Statistics.DownloadsTotalCount,
			)
		}
	}

	return data.Frames{frame}
}

// GetAllPackages lists packages in a repository
func GetAllPackages(ctx context.Context, client models.Client, opts models.ListPackagesOptions) (Packages, error) {
	s := strings.Split(opts.Names, ",")
	names := make([]githubv4.String, len(s))
	for i, v := range s {
		names[i] = githubv4.String(strings.TrimSpace(v))
	}

	var (
		variables = map[string]interface{}{
			"cursor":         (*githubv4.String)(nil),
			"versionsCursor": (*githubv4.String)(nil),
			"owner":          githubv4.String(opts.Owner),
			"name":           githubv4.String(opts.Repository),
			"names":          names,
			"packageType":    opts.PackageType,
		}

		packages = Packages{}
	)

	for {
		q := &QueryListPackages{}
		if err := client.Query(ctx, q, variables); err != nil {
			return nil, errors.WithStack(err)
		}

		p := make(Packages, len(q.Repository.Packages.Nodes))

		// Retrieve versions for each package
		for i, v := range q.Repository.Packages.Nodes {
			p[i] = Package{
				Name:        v.Name,
				PackageType: v.PackageType,
				Statistics:  v.Statistics,
			}

			for {
				p[i].Versions = append(p[i].Versions, v.Versions.Nodes...)
				if !v.Versions.PageInfo.HasNextPage {
					break
				}

				var next queryPackageVersionsPage
				if err := client.Query(ctx, &next, map[string]any{"id": v.ID, "versionsCursor": v.Versions.PageInfo.EndCursor}); err != nil {
					return nil, errors.WithStack(err)
				}
				v.Versions = next.Node.Package.Versions
			}
		}

		packages = append(packages, p...)

		if !q.Repository.Packages.PageInfo.HasNextPage {
			break
		}
		variables["cursor"] = q.Repository.Packages.PageInfo.EndCursor
	}

	return packages, nil
}
