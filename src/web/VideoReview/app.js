(function () {
    const apiBase = "/system/videoreview";
    const state = {
        projects: [],
        snapshot: null,
        currentProjectId: "",
        currentAssetId: "",
        currentVersionId: "",
        activeCommentId: "",
        capturedMS: 0,
        draftShapes: [],
        drawingMode: false,
        drawTool: "pen",
        drawShape: null,
        openedFile: null,
        lastLinkURL: ""
    };

    const els = {};

    document.addEventListener("DOMContentLoaded", function () {
        cacheElements();
        bindEvents();
        hydrateOpenedFile();
        loadProjects();
        updateCapturedTime();
    });

    function cacheElements() {
        [
            "projectCount", "refreshProjectsBtn", "projectForm", "projectTitle",
            "projectDescription", "projectList", "activeProjectTitle",
            "activeProjectMeta", "copyLinkBtn", "newLinkBtn", "emptyState",
            "projectView", "assetTabs", "assetForm", "assetTitle",
            "versionForm", "versionSelect", "videoPath", "versionNotes",
            "reviewVideo", "annotationCanvas", "timeline", "timelineFill",
            "timelineMarkers", "playBtn", "muteBtn", "volumeSlider",
            "timeLabel", "drawToggleBtn", "fullscreenBtn", "annotationTools",
            "annotationColor", "annotationWidth", "undoAnnotationBtn",
            "clearAnnotationBtn", "saveAnnotationBtn", "commentForm",
            "commentTime", "captureTimeBtn", "commentBody", "commentsList",
            "linkDialog", "linkForm", "linkLabel", "linkPasscode",
            "createLinkBtn", "cancelLinkBtn", "toast"
        ].forEach(function (id) {
            els[id] = document.getElementById(id);
        });
    }

    function bindEvents() {
        els.refreshProjectsBtn.addEventListener("click", loadProjects);
        els.projectForm.addEventListener("submit", createProject);
        els.assetForm.addEventListener("submit", createAsset);
        els.versionForm.addEventListener("submit", createVersion);
        els.versionSelect.addEventListener("change", function () {
            selectVersion(els.versionSelect.value);
        });
        els.playBtn.addEventListener("click", togglePlay);
        els.muteBtn.addEventListener("click", toggleMute);
        els.volumeSlider.addEventListener("input", function () {
            els.reviewVideo.volume = Number(els.volumeSlider.value);
        });
        els.timeline.addEventListener("click", seekTimeline);
        els.reviewVideo.addEventListener("timeupdate", onTimeUpdate);
        els.reviewVideo.addEventListener("durationchange", renderTimelineMarkers);
        els.reviewVideo.addEventListener("loadedmetadata", function () {
            resizeCanvas();
            updateCapturedTime();
            onTimeUpdate();
        });
        els.reviewVideo.addEventListener("play", updatePlayButton);
        els.reviewVideo.addEventListener("pause", updatePlayButton);
        els.drawToggleBtn.addEventListener("click", toggleDrawing);
        els.fullscreenBtn.addEventListener("click", enterFullscreen);
        els.captureTimeBtn.addEventListener("click", updateCapturedTime);
        els.commentForm.addEventListener("submit", createComment);
        els.commentsList.addEventListener("click", onCommentClick);
        els.newLinkBtn.addEventListener("click", openLinkDialog);
        els.copyLinkBtn.addEventListener("click", copyLastLink);
        els.linkForm.addEventListener("submit", createLink);
        els.cancelLinkBtn.addEventListener("click", closeLinkDialog);
        els.annotationCanvas.addEventListener("pointerdown", startDrawing);
        els.annotationCanvas.addEventListener("pointermove", continueDrawing);
        els.annotationCanvas.addEventListener("pointerup", stopDrawing);
        els.annotationCanvas.addEventListener("pointercancel", stopDrawing);
        els.undoAnnotationBtn.addEventListener("click", undoAnnotation);
        els.clearAnnotationBtn.addEventListener("click", clearDraftAnnotation);
        els.saveAnnotationBtn.addEventListener("click", saveAnnotationForActiveComment);
        window.addEventListener("resize", resizeCanvas);
        document.querySelectorAll(".tool-option").forEach(function (button) {
            button.addEventListener("click", function () {
                state.drawTool = button.dataset.tool;
                document.querySelectorAll(".tool-option").forEach(function (item) {
                    item.classList.toggle("active", item === button);
                });
            });
        });
    }

    function hydrateOpenedFile() {
        if (typeof ao_module_loadInputFiles !== "function") {
            return;
        }
        try {
            const files = ao_module_loadInputFiles();
            if (files && files.length > 0) {
                state.openedFile = files[0];
                els.videoPath.value = state.openedFile.filepath || "";
                els.assetTitle.value = state.openedFile.filename || "Review asset";
            }
        } catch (err) {
            state.openedFile = null;
        }
    }

    async function request(path, payload) {
        const options = payload === undefined ? {} : {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(payload)
        };
        const response = await fetch(apiBase + path, options);
        const data = await response.json();
        if (!response.ok || data.error) {
            throw new Error(data.error || "Request failed");
        }
        return data;
    }

    async function loadProjects() {
        try {
            state.projects = await request("/projects");
            renderProjects();
            if (!state.currentProjectId && state.projects.length > 0) {
                await selectProject(state.projects[0].project.id);
            }
        } catch (err) {
            showToast(err.message);
        }
    }

    function renderProjects() {
        els.projectCount.textContent = state.projects.length + (state.projects.length === 1 ? " project" : " projects");
        els.projectList.innerHTML = "";
        state.projects.forEach(function (summary) {
            const button = document.createElement("button");
            button.type = "button";
            button.className = "project-item" + (summary.project.id === state.currentProjectId ? " active" : "");
            button.innerHTML = "<strong></strong><span></span>";
            button.querySelector("strong").textContent = summary.project.title;
            button.querySelector("span").textContent = summary.role + " · " + summary.assets + " assets";
            button.addEventListener("click", function () {
                selectProject(summary.project.id);
            });
            els.projectList.appendChild(button);
        });
    }

    async function createProject(event) {
        event.preventDefault();
        try {
            const project = await request("/project/create", {
                title: els.projectTitle.value,
                description: els.projectDescription.value
            });
            els.projectTitle.value = "";
            els.projectDescription.value = "";
            await loadProjects();
            await selectProject(project.id);
        } catch (err) {
            showToast(err.message);
        }
    }

    async function selectProject(projectID) {
        try {
            state.currentProjectId = projectID;
            state.snapshot = await request("/project/get?id=" + encodeURIComponent(projectID));
            const firstAsset = state.snapshot.assets[0];
            state.currentAssetId = firstAsset ? firstAsset.asset.id : "";
            const currentVersion = firstAsset && firstAsset.versions.length > 0 ? firstAsset.versions[firstAsset.versions.length - 1].version : null;
            state.currentVersionId = currentVersion ? currentVersion.id : "";
            state.activeCommentId = "";
            state.draftShapes = [];
            renderProjects();
            renderProject();
        } catch (err) {
            showToast(err.message);
        }
    }

    function renderProject() {
        if (!state.snapshot) {
            els.emptyState.classList.remove("hidden");
            els.projectView.classList.add("hidden");
            return;
        }
        els.emptyState.classList.add("hidden");
        els.projectView.classList.remove("hidden");
        els.activeProjectTitle.textContent = state.snapshot.project.title;
        els.activeProjectMeta.textContent = state.snapshot.role + " · " + state.snapshot.assets.length + " assets";
        els.newLinkBtn.disabled = state.snapshot.role !== "owner" && state.snapshot.role !== "editor";
        els.copyLinkBtn.disabled = !state.lastLinkURL;
        renderAssets();
        renderVersions();
        selectVersion(state.currentVersionId);
    }

    function renderAssets() {
        els.assetTabs.innerHTML = "";
        state.snapshot.assets.forEach(function (assetSnapshot) {
            const button = document.createElement("button");
            button.type = "button";
            button.className = "asset-tab" + (assetSnapshot.asset.id === state.currentAssetId ? " active" : "");
            button.textContent = assetSnapshot.asset.title;
            button.addEventListener("click", function () {
                state.currentAssetId = assetSnapshot.asset.id;
                const lastVersion = assetSnapshot.versions[assetSnapshot.versions.length - 1];
                state.currentVersionId = lastVersion ? lastVersion.version.id : "";
                state.activeCommentId = "";
                state.draftShapes = [];
                renderProject();
            });
            els.assetTabs.appendChild(button);
        });
    }

    async function createAsset(event) {
        event.preventDefault();
        if (!state.currentProjectId) {
            return;
        }
        try {
            const asset = await request("/asset/create", {
                projectId: state.currentProjectId,
                title: els.assetTitle.value
            });
            els.assetTitle.value = "";
            await reloadSnapshot();
            state.currentAssetId = asset.id;
            state.currentVersionId = "";
            renderProject();
        } catch (err) {
            showToast(err.message);
        }
    }

    function renderVersions() {
        els.versionSelect.innerHTML = "";
        const assetSnapshot = currentAsset();
        if (!assetSnapshot) {
            els.versionSelect.disabled = true;
            return;
        }
        els.versionSelect.disabled = false;
        assetSnapshot.versions.forEach(function (versionSnapshot) {
            const option = document.createElement("option");
            option.value = versionSnapshot.version.id;
            option.textContent = "v" + versionSnapshot.version.versionNum + " · " + versionSnapshot.version.filename;
            els.versionSelect.appendChild(option);
        });
        els.versionSelect.value = state.currentVersionId || "";
        if (state.openedFile && !els.videoPath.value) {
            els.videoPath.value = state.openedFile.filepath || "";
        }
    }

    async function createVersion(event) {
        event.preventDefault();
        if (!state.currentAssetId) {
            showToast("Add an asset first");
            return;
        }
        try {
            const version = await request("/version/create", {
                assetId: state.currentAssetId,
                vpath: els.videoPath.value,
                filename: fileNameFromPath(els.videoPath.value),
                notes: els.versionNotes.value
            });
            els.versionNotes.value = "";
            await reloadSnapshot();
            state.currentVersionId = version.id;
            renderProject();
        } catch (err) {
            showToast(err.message);
        }
    }

    async function reloadSnapshot() {
        state.snapshot = await request("/project/get?id=" + encodeURIComponent(state.currentProjectId));
    }

    function selectVersion(versionID) {
        state.currentVersionId = versionID || "";
        state.activeCommentId = "";
        state.draftShapes = [];
        els.versionSelect.value = state.currentVersionId;
        if (!state.currentVersionId) {
            els.reviewVideo.removeAttribute("src");
            els.reviewVideo.load();
            renderComments();
            redrawAnnotations();
            return;
        }
        els.reviewVideo.src = apiBase + "/media?versionId=" + encodeURIComponent(state.currentVersionId);
        els.reviewVideo.load();
        renderComments();
        renderTimelineMarkers();
        resizeCanvas();
    }

    function currentAsset() {
        if (!state.snapshot) {
            return null;
        }
        return state.snapshot.assets.find(function (assetSnapshot) {
            return assetSnapshot.asset.id === state.currentAssetId;
        }) || null;
    }

    function currentVersion() {
        const assetSnapshot = currentAsset();
        if (!assetSnapshot) {
            return null;
        }
        return assetSnapshot.versions.find(function (versionSnapshot) {
            return versionSnapshot.version.id === state.currentVersionId;
        }) || null;
    }

    function commentsForCurrentVersion() {
        const versionSnapshot = currentVersion();
        return versionSnapshot ? versionSnapshot.comments : [];
    }

    function renderComments() {
        els.commentsList.innerHTML = "";
        commentsForCurrentVersion().forEach(function (commentSnapshot) {
            const comment = commentSnapshot.comment;
            const card = document.createElement("article");
            card.className = "comment-card" + (comment.id === state.activeCommentId ? " active" : "");
            card.dataset.commentId = comment.id;

            const top = document.createElement("div");
            top.className = "comment-top";
            const timeButton = document.createElement("button");
            timeButton.type = "button";
            timeButton.className = "comment-time";
            timeButton.dataset.action = "seek";
            timeButton.textContent = formatTimeMS(comment.timecodeMs);
            const meta = document.createElement("span");
            meta.textContent = comment.authorName || comment.authorUser || "Reviewer";
            top.appendChild(timeButton);
            top.appendChild(meta);

            const body = document.createElement("p");
            body.textContent = comment.body;

            const actions = document.createElement("div");
            actions.className = "comment-actions";
            const annotate = document.createElement("button");
            annotate.type = "button";
            annotate.className = "secondary-button";
            annotate.dataset.action = "annotate";
            annotate.innerHTML = '<i class="paint brush icon"></i><span>Annotate</span>';
            const badge = document.createElement("span");
            badge.className = "badge";
            badge.textContent = commentSnapshot.annotations.length + " annotations";
            actions.appendChild(annotate);
            actions.appendChild(badge);

            card.appendChild(top);
            card.appendChild(body);
            card.appendChild(actions);
            els.commentsList.appendChild(card);
        });
        renderTimelineMarkers();
        redrawAnnotations();
    }

    async function createComment(event) {
        event.preventDefault();
        if (!state.currentVersionId) {
            showToast("Add a version first");
            return;
        }
        try {
            const comment = await request("/comment/create", {
                versionId: state.currentVersionId,
                timecodeMs: state.capturedMS,
                body: els.commentBody.value
            });
            if (state.draftShapes.length > 0) {
                await request("/annotation/create", annotationPayload(comment.id));
            }
            els.commentBody.value = "";
            state.activeCommentId = comment.id;
            state.draftShapes = [];
            await reloadSnapshot();
            renderProject();
            seekToMS(comment.timecodeMs);
        } catch (err) {
            showToast(err.message);
        }
    }

    function onCommentClick(event) {
        const card = event.target.closest(".comment-card");
        if (!card) {
            return;
        }
        const commentID = card.dataset.commentId;
        const commentSnapshot = commentsForCurrentVersion().find(function (item) {
            return item.comment.id === commentID;
        });
        if (!commentSnapshot) {
            return;
        }
        state.activeCommentId = commentID;
        if (event.target.closest("[data-action='annotate']")) {
            state.draftShapes = [];
            setDrawingMode(true);
        }
        seekToMS(commentSnapshot.comment.timecodeMs);
        renderComments();
    }

    async function saveAnnotationForActiveComment() {
        if (!state.activeCommentId) {
            showToast("Select a top-level comment first");
            return;
        }
        if (state.draftShapes.length === 0) {
            showToast("Draw on the video first");
            return;
        }
        try {
            await request("/annotation/create", annotationPayload(state.activeCommentId));
            state.draftShapes = [];
            await reloadSnapshot();
            renderProject();
            showToast("Annotation saved");
        } catch (err) {
            showToast(err.message);
        }
    }

    function annotationPayload(commentID) {
        return {
            commentId: commentID,
            frameWidth: els.reviewVideo.videoWidth || els.annotationCanvas.clientWidth,
            frameHeight: els.reviewVideo.videoHeight || els.annotationCanvas.clientHeight,
            shapes: state.draftShapes
        };
    }

    function renderTimelineMarkers() {
        els.timelineMarkers.innerHTML = "";
        const duration = els.reviewVideo.duration;
        if (!Number.isFinite(duration) || duration <= 0) {
            return;
        }
        commentsForCurrentVersion().forEach(function (commentSnapshot) {
            if (commentSnapshot.comment.parentId) {
                return;
            }
            const marker = document.createElement("button");
            marker.type = "button";
            marker.className = "timeline-marker";
            marker.title = formatTimeMS(commentSnapshot.comment.timecodeMs);
            marker.style.left = Math.min(100, Math.max(0, commentSnapshot.comment.timecodeMs / 1000 / duration * 100)) + "%";
            marker.addEventListener("click", function (event) {
                event.stopPropagation();
                state.activeCommentId = commentSnapshot.comment.id;
                seekToMS(commentSnapshot.comment.timecodeMs);
                renderComments();
            });
            els.timelineMarkers.appendChild(marker);
        });
    }

    function togglePlay() {
        if (!state.currentVersionId) {
            return;
        }
        if (els.reviewVideo.paused) {
            els.reviewVideo.play();
        } else {
            els.reviewVideo.pause();
        }
    }

    function updatePlayButton() {
        els.playBtn.innerHTML = els.reviewVideo.paused ? '<i class="play icon"></i>' : '<i class="pause icon"></i>';
    }

    function toggleMute() {
        els.reviewVideo.muted = !els.reviewVideo.muted;
        els.muteBtn.innerHTML = els.reviewVideo.muted ? '<i class="volume off icon"></i>' : '<i class="volume up icon"></i>';
    }

    function seekTimeline(event) {
        const rect = els.timeline.getBoundingClientRect();
        const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
        if (Number.isFinite(els.reviewVideo.duration)) {
            els.reviewVideo.currentTime = ratio * els.reviewVideo.duration;
            updateCapturedTime();
        }
    }

    function onTimeUpdate() {
        const duration = Number.isFinite(els.reviewVideo.duration) ? els.reviewVideo.duration : 0;
        const current = els.reviewVideo.currentTime || 0;
        els.timelineFill.style.width = duration > 0 ? (current / duration * 100) + "%" : "0%";
        els.timeLabel.textContent = formatTime(current) + " / " + formatTime(duration);
        if (!document.activeElement || document.activeElement !== els.commentBody) {
            state.capturedMS = Math.round(current * 1000);
            els.commentTime.textContent = formatTimeMS(state.capturedMS);
        }
    }

    function updateCapturedTime() {
        state.capturedMS = Math.round((els.reviewVideo.currentTime || 0) * 1000);
        els.commentTime.textContent = formatTimeMS(state.capturedMS);
    }

    function seekToMS(ms) {
        els.reviewVideo.currentTime = Math.max(0, ms / 1000);
        els.reviewVideo.pause();
        updateCapturedTime();
        redrawAnnotations();
    }

    function toggleDrawing() {
        setDrawingMode(!state.drawingMode);
    }

    function setDrawingMode(enabled) {
        state.drawingMode = enabled;
        els.annotationTools.classList.toggle("hidden", !enabled);
        els.annotationCanvas.classList.toggle("drawing", enabled);
        els.drawToggleBtn.classList.toggle("active", enabled);
    }

    function resizeCanvas() {
        const canvas = els.annotationCanvas;
        const rect = canvas.getBoundingClientRect();
        canvas.width = Math.max(1, Math.round(rect.width));
        canvas.height = Math.max(1, Math.round(rect.height));
        redrawAnnotations();
    }

    function canvasPoint(event) {
        const rect = els.annotationCanvas.getBoundingClientRect();
        return {
            x: Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width)),
            y: Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height))
        };
    }

    function startDrawing(event) {
        if (!state.drawingMode) {
            return;
        }
        els.annotationCanvas.setPointerCapture(event.pointerId);
        const point = canvasPoint(event);
        state.drawShape = {
            type: state.drawTool,
            color: els.annotationColor.value,
            width: Number(els.annotationWidth.value),
            points: [point]
        };
        if (state.drawTool !== "pen") {
            state.drawShape.points.push(point);
        }
        redrawAnnotations();
    }

    function continueDrawing(event) {
        if (!state.drawShape) {
            return;
        }
        const point = canvasPoint(event);
        if (state.drawShape.type === "pen") {
            state.drawShape.points.push(point);
        } else {
            state.drawShape.points[1] = point;
        }
        redrawAnnotations();
    }

    function stopDrawing(event) {
        if (!state.drawShape) {
            return;
        }
        els.annotationCanvas.releasePointerCapture(event.pointerId);
        if (state.drawShape.points.length > 1) {
            state.draftShapes.push(state.drawShape);
        }
        state.drawShape = null;
        redrawAnnotations();
    }

    function undoAnnotation() {
        state.draftShapes.pop();
        redrawAnnotations();
    }

    function clearDraftAnnotation() {
        state.draftShapes = [];
        state.drawShape = null;
        redrawAnnotations();
    }

    function redrawAnnotations() {
        const canvas = els.annotationCanvas;
        const ctx = canvas.getContext("2d");
        ctx.clearRect(0, 0, canvas.width, canvas.height);
        const shapes = savedShapesForActiveComment().concat(state.draftShapes);
        if (state.drawShape) {
            shapes.push(state.drawShape);
        }
        shapes.forEach(function (shape) {
            drawShape(ctx, canvas, shape);
        });
    }

    function savedShapesForActiveComment() {
        if (!state.activeCommentId) {
            return [];
        }
        const snapshot = commentsForCurrentVersion().find(function (item) {
            return item.comment.id === state.activeCommentId;
        });
        if (!snapshot) {
            return [];
        }
        return snapshot.annotations.reduce(function (all, annotation) {
            return all.concat(Array.isArray(annotation.shapes) ? annotation.shapes : []);
        }, []);
    }

    function drawShape(ctx, canvas, shape) {
        const points = shape.points || [];
        if (points.length === 0) {
            return;
        }
        ctx.save();
        ctx.strokeStyle = shape.color || "#00b7ff";
        ctx.fillStyle = shape.color || "#00b7ff";
        ctx.lineWidth = shape.width || 5;
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        const toXY = function (point) {
            return [point.x * canvas.width, point.y * canvas.height];
        };
        if (shape.type === "rect" && points.length > 1) {
            const a = toXY(points[0]);
            const b = toXY(points[1]);
            ctx.strokeRect(a[0], a[1], b[0] - a[0], b[1] - a[1]);
        } else if (shape.type === "arrow" && points.length > 1) {
            const a = toXY(points[0]);
            const b = toXY(points[1]);
            drawArrow(ctx, a[0], a[1], b[0], b[1]);
        } else {
            ctx.beginPath();
            points.forEach(function (point, index) {
                const xy = toXY(point);
                if (index === 0) {
                    ctx.moveTo(xy[0], xy[1]);
                } else {
                    ctx.lineTo(xy[0], xy[1]);
                }
            });
            ctx.stroke();
        }
        ctx.restore();
    }

    function drawArrow(ctx, x1, y1, x2, y2) {
        const angle = Math.atan2(y2 - y1, x2 - x1);
        const head = 16;
        ctx.beginPath();
        ctx.moveTo(x1, y1);
        ctx.lineTo(x2, y2);
        ctx.stroke();
        ctx.beginPath();
        ctx.moveTo(x2, y2);
        ctx.lineTo(x2 - head * Math.cos(angle - Math.PI / 6), y2 - head * Math.sin(angle - Math.PI / 6));
        ctx.lineTo(x2 - head * Math.cos(angle + Math.PI / 6), y2 - head * Math.sin(angle + Math.PI / 6));
        ctx.closePath();
        ctx.fill();
    }

    function enterFullscreen() {
        const stage = document.getElementById("videoStage");
        if (stage.requestFullscreen) {
            stage.requestFullscreen();
        }
    }

    function openLinkDialog() {
        els.linkLabel.value = "";
        els.linkPasscode.value = "";
        if (els.linkDialog.showModal) {
            els.linkDialog.showModal();
        } else {
            els.linkDialog.classList.remove("hidden");
        }
    }

    function closeLinkDialog() {
        if (els.linkDialog.close) {
            els.linkDialog.close();
        } else {
            els.linkDialog.classList.add("hidden");
        }
    }

    async function createLink(event) {
        event.preventDefault();
        if (!state.currentProjectId) {
            return;
        }
        try {
            const link = await request("/link/create", {
                projectId: state.currentProjectId,
                label: els.linkLabel.value,
                passcode: els.linkPasscode.value
            });
            state.lastLinkURL = location.origin + link.url;
            els.copyLinkBtn.disabled = false;
            if (els.linkDialog.close) {
                els.linkDialog.close();
            }
            await navigator.clipboard.writeText(state.lastLinkURL);
            showToast("Review link copied");
            await reloadSnapshot();
        } catch (err) {
            showToast(err.message);
        }
    }

    async function copyLastLink() {
        if (!state.lastLinkURL) {
            return;
        }
        await navigator.clipboard.writeText(state.lastLinkURL);
        showToast("Review link copied");
    }

    function fileNameFromPath(vpath) {
        const clean = (vpath || "").split(/[\\/]/).pop();
        return clean || "Video";
    }

    function formatTimeMS(ms) {
        return formatTime(Math.max(0, ms) / 1000);
    }

    function formatTime(seconds) {
        seconds = Number.isFinite(seconds) ? Math.max(0, seconds) : 0;
        const total = Math.floor(seconds);
        const h = Math.floor(total / 3600);
        const m = Math.floor((total % 3600) / 60);
        const s = total % 60;
        if (h > 0) {
            return h + ":" + pad(m) + ":" + pad(s);
        }
        return pad(m) + ":" + pad(s);
    }

    function pad(value) {
        return String(value).padStart(2, "0");
    }

    function showToast(message) {
        els.toast.textContent = message;
        els.toast.classList.remove("hidden");
        clearTimeout(showToast.timer);
        showToast.timer = setTimeout(function () {
            els.toast.classList.add("hidden");
        }, 3200);
    }
})();
