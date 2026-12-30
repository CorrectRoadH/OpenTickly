package bootstrap

import (
	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
)

func (server *publicTrackOpenAPIServer) GetMe(
	ctx *echo.Context,
	params publictrackapi.GetMeParams,
) error {
	if lo.FromPtr(params.WithRelatedData) {
		return server.getMeWithRelatedData(ctx)
	}
	return server.identity.GetPublicTrackMe(ctx)
}

func (server *publicTrackOpenAPIServer) PutMe(ctx *echo.Context) error {
	return server.identity.PutPublicTrackMe(ctx)
}

func (server *publicTrackOpenAPIServer) PostMeAcceptTos(ctx *echo.Context) error {
	return server.identity.PostPublicTrackMeAcceptTOS(ctx)
}

func (server *publicTrackOpenAPIServer) PostCloseAccount(ctx *echo.Context) error {
	return server.identity.PostPublicTrackCloseAccount(ctx)
}

func (server *publicTrackOpenAPIServer) PostMeDisableProductEmails(
	ctx *echo.Context,
	disableCode string,
) error {
	return server.identity.PostPublicTrackDisableProductEmails(ctx, disableCode)
}

func (server *publicTrackOpenAPIServer) PostMeDisableWeeklyReport(
	ctx *echo.Context,
	weeklyReportCode string,
) error {
	return server.identity.PostPublicTrackDisableWeeklyReport(ctx, weeklyReportCode)
}

func (server *publicTrackOpenAPIServer) GetPreferences(ctx *echo.Context) error {
	return server.identity.GetPublicTrackPreferences(ctx)
}

func (server *publicTrackOpenAPIServer) PostPreferences(ctx *echo.Context) error {
	return server.identity.PostPublicTrackPreferences(ctx)
}

func (server *publicTrackOpenAPIServer) GetPreferencesClient(
	ctx *echo.Context,
	client publictrackapi.GetPreferencesClientParamsClient,
) error {
	return server.identity.GetPublicTrackPreferencesClient(ctx, string(client))
}

func (server *publicTrackOpenAPIServer) PostPreferencesClient(
	ctx *echo.Context,
	client publictrackapi.PostPreferencesClientParamsClient,
) error {
	return server.identity.PostPublicTrackPreferencesClient(ctx, string(client))
}

func (server *publicTrackOpenAPIServer) PostResetToken(ctx *echo.Context) error {
	return server.identity.PostPublicTrackResetToken(ctx)
}

func (server *publicTrackOpenAPIServer) GetMeFeatures(ctx *echo.Context) error {
	return server.identity.GetPublicTrackMeFeatures(ctx)
}

func (server *publicTrackOpenAPIServer) GetMeFlags(ctx *echo.Context) error {
	return server.identity.GetPublicTrackMeFlags(ctx)
}

func (server *publicTrackOpenAPIServer) PostMeFlags(ctx *echo.Context) error {
	return server.identity.PostPublicTrackMeFlags(ctx)
}

func (server *publicTrackOpenAPIServer) GetMeLogged(ctx *echo.Context) error {
	return server.identity.GetPublicTrackMeLogged(ctx)
}

func (server *publicTrackOpenAPIServer) GetMeId(ctx *echo.Context) error {
	return server.identity.GetPublicTrackMeID(ctx)
}

func (server *publicTrackOpenAPIServer) GetMeLocation(ctx *echo.Context) error {
	return server.identity.GetPublicTrackMeLocation(ctx)
}

func (server *publicTrackOpenAPIServer) GetPushServices(ctx *echo.Context) error {
	return server.identity.GetPublicTrackPushServices(ctx)
}

func (server *publicTrackOpenAPIServer) PostPushServices(ctx *echo.Context) error {
	return server.identity.PostPublicTrackPushServices(ctx)
}

func (server *publicTrackOpenAPIServer) DeletePushServices(ctx *echo.Context) error {
	return server.identity.DeletePublicTrackPushServices(ctx)
}

func (server *publicTrackOpenAPIServer) GetDesktopLogin(ctx *echo.Context) error {
	return server.identity.GetPublicTrackDesktopLogin(ctx)
}

func (server *publicTrackOpenAPIServer) PostDesktopLoginTokens(ctx *echo.Context) error {
	return server.identity.PostPublicTrackDesktopLoginTokens(ctx)
}

func (server *publicTrackOpenAPIServer) PostUnifiedFeedback(ctx *echo.Context) error {
	return server.identity.PostUnifiedFeedback(ctx)
}

func (server *publicTrackOpenAPIServer) PostSmailContact(ctx *echo.Context) error {
	return server.identity.PostSmailContact(ctx)
}

func (server *publicTrackOpenAPIServer) PostSmailDemo(ctx *echo.Context) error {
	return server.identity.PostSmailDemo(ctx)
}

func (server *publicTrackOpenAPIServer) PostSmailMeet(ctx *echo.Context) error {
	return server.identity.PostSmailMeet(ctx)
}

func (server *publicTrackOpenAPIServer) GetAvatars(ctx *echo.Context) error {
	return server.identity.GetPublicTrackAvatars(ctx)
}

func (server *publicTrackOpenAPIServer) PostAvatars(ctx *echo.Context) error {
	return server.identity.PostPublicTrackAvatars(ctx)
}

func (server *publicTrackOpenAPIServer) DeleteAvatars(ctx *echo.Context) error {
	return server.identity.DeletePublicTrackAvatars(ctx)
}

func (server *publicTrackOpenAPIServer) PostUseGravatar(ctx *echo.Context) error {
	return server.identity.PostPublicTrackUseGravatar(ctx)
}
