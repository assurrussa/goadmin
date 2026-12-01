//go:build starter_smoke

package main

import (
	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/host"
)

const (
	navigationReportPath        = "/navigation-report"
	navigationReportDetailPath  = navigationReportPath + "/detail"
	navigationReportTitle       = "Activity report"
	navigationReportDetailTitle = "Activity detail"
	navigationReportKey         = "example.navigation-report"
	navigationReportDomain      = "navigation-report"
)

type navigationReport struct{}

func (navigationReport) Descriptor() host.FeatureDescriptor {
	permission := host.NewPermissionKey(navigationReportDomain, host.PermissionActionRead)
	return host.FeatureDescriptor{
		Key:         navigationReportKey,
		Permissions: []host.PermissionKey{permission},
		Menu: host.Menu{Sections: []host.Section{{
			Key:   "system",
			Items: []host.Item{{Name: navigationReportTitle, Href: navigationReportPath, Icon: "chart", PermissionKey: permission}},
		}}},
		ClientRequirements: []host.ClientExtensionRequirement{{
			Key:         navigationReportKey,
			APIVersion:  host.ClientExtensionAPIVersion,
			Fingerprint: "sha256:d42610177f8288350b0006204479cae95caeca2b5e22a473e6df252e1fc7b985",
		}},
	}
}

func (navigationReport) Build(menu host.Menu) host.ExtensionBuilder {
	source := host.NavigationSource{
		Path: navigationReportPath, QueryKeys: []string{"period"}, Fallback: navigationReportPath,
	}
	return func(app *host.App) (*host.Extension, error) {
		guard := app.Guard(navigationReportDomain, host.PermissionActionRead)
		return host.NewExtension().WithRegister(func(routes *fiber.App) {
			routes.Get(navigationReportPath, guard, func(c fiber.Ctx) error {
				period := "week"
				if c.Query("period") == "month" {
					period = "month"
				}
				return app.Render(c, "navigation-report/Index", map[string]any{"period": period})
			})
			routes.Get(navigationReportDetailPath, guard, func(c fiber.Ctx) error {
				var raw string
				if values := c.Request().URI().QueryArgs().PeekMulti("returnTo"); len(values) == 1 {
					raw = string(values[0])
				}
				returnHref := source.ReturnHref(raw)
				host.WithBreadcrumbs(c, app, menu, []host.Breadcrumb{
					{Name: navigationReportTitle, Href: returnHref},
					{Name: navigationReportDetailTitle},
				})
				return app.Render(c, "navigation-report/Detail", map[string]any{"returnHref": returnHref})
			})
		}), nil
	}
}

func navigationReportModule() host.Module {
	return host.DefinedFeatureModule(host.ModuleDescriptor{
		Key:    navigationReportKey,
		Routes: []string{"GET " + navigationReportPath, "GET " + navigationReportDetailPath},
	}, navigationReport{})
}
