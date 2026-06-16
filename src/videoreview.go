package main

import (
	"net/http"
	"path/filepath"
	"time"

	"imuslab.com/arozos/mod/info/logger"
	prout "imuslab.com/arozos/mod/prouter"
	"imuslab.com/arozos/mod/utils"
	videoreview "imuslab.com/arozos/mod/videoreview"
)

var videoReviewServer *videoreview.Server

func VideoReviewInit() {
	manager, err := videoreview.NewManager(sysdb)
	if err != nil {
		logger.PrintAndLog(videoreview.ModuleName, "failed to initialize video review storage", err)
		return
	}
	videoReviewServer = videoreview.NewServer(manager, userHandler, filepath.Join("web", "VideoReview", "public", "review.html"))

	router := prout.NewModuleRouter(prout.RouterOption{
		ModuleName:  videoreview.ModuleName,
		AdminOnly:   false,
		UserHandler: userHandler,
		DeniedHandler: func(w http.ResponseWriter, r *http.Request) {
			utils.SendErrorResponse(w, "Permission Denied")
		},
	})

	router.HandleFunc("/system/videoreview/projects", videoReviewServer.HandleListProjects)
	router.HandleFunc("/system/videoreview/project/create", videoReviewServer.HandleCreateProject)
	router.HandleFunc("/system/videoreview/project/get", videoReviewServer.HandleGetProject)
	router.HandleFunc("/system/videoreview/asset/create", videoReviewServer.HandleCreateAsset)
	router.HandleFunc("/system/videoreview/version/create", videoReviewServer.HandleCreateVersion)
	router.HandleFunc("/system/videoreview/comment/create", videoReviewServer.HandleCreateComment)
	router.HandleFunc("/system/videoreview/annotation/create", videoReviewServer.HandleCreateAnnotation)
	router.HandleFunc("/system/videoreview/decision/create", videoReviewServer.HandleCreateDecision)
	router.HandleFunc("/system/videoreview/link/create", videoReviewServer.HandleCreateLink)
	router.HandleFunc("/system/videoreview/link/revoke", videoReviewServer.HandleRevokeLink)
	router.HandleFunc("/system/videoreview/media", videoReviewServer.HandleInternalMedia)

	// Public endpoints are deliberately raw routes: each request is gated by an
	// opaque review token and, when configured, an unlock nonce from the passcode.
	http.HandleFunc("/review/", videoReviewServer.HandlePublicPage)                                              // arozos-lint-ignore intentionally public token-gated review page
	http.HandleFunc("/api/videoreview/public/bootstrap", videoReviewServer.HandlePublicBootstrap)                // arozos-lint-ignore intentionally public token-gated review API
	http.HandleFunc("/api/videoreview/public/unlock", videoReviewServer.HandlePublicUnlock)                      // arozos-lint-ignore intentionally public token-gated review API
	http.HandleFunc("/api/videoreview/public/comment/create", videoReviewServer.HandlePublicCreateComment)       // arozos-lint-ignore intentionally public token-gated review API
	http.HandleFunc("/api/videoreview/public/annotation/create", videoReviewServer.HandlePublicCreateAnnotation) // arozos-lint-ignore intentionally public token-gated review API
	http.HandleFunc("/api/videoreview/public/decision/create", videoReviewServer.HandlePublicCreateDecision)     // arozos-lint-ignore intentionally public token-gated review API
	http.HandleFunc("/api/videoreview/public/media", videoReviewServer.HandlePublicMedia)                        // arozos-lint-ignore intentionally public token-gated review media API

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			manager.CleanupPublicAccess()
		}
	}()
}
