(function () {
    const apiBase = "/api/videoreview/public";
    const token = decodeURIComponent(location.pathname.replace(/^\/review\//, "").replace(/\/$/, ""));
    const state = {
        nonce: localStorage.getItem("vr_nonce_" + token) || "",
        snapshot: null,
        currentAssetId: "",
        currentVersionId: "",
        activeCommentId: "",
        capturedMS: 0,
        draftShapes: [],
        drawingMode: false,
        drawTool: "pen",
        drawShape: null
    };

    const els = {};

    document.addEventListener("DOMContentLoaded", function () {
        cacheElements();
        bindEvents();
        bootstrap();
    });

    function cacheElements() {
        [
            "unlockView", "unlockForm", "unlockTitle", "reviewerName",
            "reviewerEmail", "passcodeInput", "reviewView", "projectTitle",
            "projectMeta", "assetSelect", "versionSelect", "reviewVideo",
            "annotationCanvas", "timeline", "timelineFill", "timelineMarkers",
            "playBtn", "drawToggleBtn", "fullscreenBtn", "timeLabel",
            "annotationTools", "annotationColor", "annotationWidth",
            "undoAnnotationBtn", "clearAnnotationBtn", "commentForm",
            "commentTime", "captureTimeBtn", "commentBody", "commentsList",
            "toast"
        ].forEach(function (id) {
            els[id] = document.getElementById(id);
        });
    }

    function bindEvents() {
        els.unlockForm.addEventListener("submit", unlock);
        els.assetSelect.addEventListener("change", function () {
            state.currentAssetId = els.assetSelect.value;
            const asset = currentAsset();
            const last = asset && asset.versions.length ? asset.versions[asset.versions.length - 1].version : null;
            state.currentVersionId = last ? last.id : "";
            renderReview();
        });
        els.versionSelect.addEventListener("change", function () {
            selectVersion(els.versionSelect.value);
        });
        els.playBtn.addEventListener("click", togglePlay);
        els.timeline.addEventListener("click", seekTimeline);
        els.reviewVideo.addEventListener("timeupdate", onTimeUpdate);
        els.reviewVideo.addEventListener("durationchange", renderTimelineMarkers);
        els.reviewVideo.addEventListener("loadedmetadata", function () {
            resizeCanvas();
            onTimeUpdate();
        });
        els.reviewVideo.addEventListener("play", updatePlayButton);
        els.reviewVideo.addEventListener("pause", updatePlayButton);
        els.drawToggleBtn.addEventListener("click", toggleDrawing);
        els.fullscreenBtn.addEventListener("click", enterFullscreen);
        els.captureTimeBtn.addEventListener("click", updateCapturedTime);
        els.commentForm.addEventListener("submit", createComment);
        els.commentsList.addEventListener("click", onCommentClick);
        document.querySelectorAll("[data-decision]").forEach(function (button) {
            button.addEventListener("click", function () {
                createDecision(button.dataset.decision);
            });
        });
        document.querySelectorAll(".tool-option").forEach(function (button) {
            button.addEventListener("click", function () {
                state.drawTool = button.dataset.tool;
                document.querySelectorAll(".tool-option").forEach(function (item) {
                    item.classList.toggle("active", item === button);
                });
            });
        });
        els.annotationCanvas.addEventListener("pointerdown", startDrawing);
        els.annotationCanvas.addEventListener("pointermove", continueDrawing);
        els.annotationCanvas.addEventListener("pointerup", stopDrawing);
        els.annotationCanvas.addEventListener("pointercancel", stopDrawing);
        els.undoAnnotationBtn.addEventListener("click", function () {
            state.draftShapes.pop();
            redrawAnnotations();
        });
        els.clearAnnotationBtn.addEventListener("click", function () {
            state.draftShapes = [];
            state.drawShape = null;
            redrawAnnotations();
        });
        window.addEventListener("resize", resizeCanvas);
    }

    async function bootstrap() {
        try {
            const data = await get("/bootstrap?token=" + encodeURIComponent(token) + "&nonce=" + encodeURIComponent(state.nonce));
            if (data.locked) {
                showUnlock(data.link);
                return;
            }
            state.snapshot = data.snapshot;
            const firstAsset = state.snapshot.assets[0];
            state.currentAssetId = firstAsset ? firstAsset.asset.id : "";
            const currentVersion = firstAsset && firstAsset.versions.length ? firstAsset.versions[firstAsset.versions.length - 1].version : null;
            state.currentVersionId = currentVersion ? currentVersion.id : "";
            showReview();
        } catch (err) {
            showToast(err.message);
            showUnlock(null);
        }
    }

    function showUnlock(link) {
        els.unlockView.classList.remove("hidden");
        els.reviewView.classList.add("hidden");
        els.unlockTitle.textContent = link && link.label ? link.label : "Video review";
        els.passcodeInput.classList.toggle("hidden", link && !link.passcodeRequired);
        els.reviewerName.value = localStorage.getItem("vr_reviewer_name") || "";
        els.reviewerEmail.value = localStorage.getItem("vr_reviewer_email") || "";
    }

    function showReview() {
        els.unlockView.classList.add("hidden");
        els.reviewView.classList.remove("hidden");
        renderReview();
    }

    async function unlock(event) {
        event.preventDefault();
        localStorage.setItem("vr_reviewer_name", els.reviewerName.value);
        localStorage.setItem("vr_reviewer_email", els.reviewerEmail.value);
        try {
            const data = await post("/unlock", {
                token: token,
                passcode: els.passcodeInput.value
            });
            state.nonce = data.nonce;
            localStorage.setItem("vr_nonce_" + token, state.nonce);
            await bootstrap();
        } catch (err) {
            showToast(err.message);
        }
    }

    async function get(path) {
        const response = await fetch(apiBase + path);
        const data = await response.json();
        if (!response.ok || data.error) {
            throw new Error(data.error || "Request failed");
        }
        return data;
    }

    async function post(path, payload) {
        const response = await fetch(apiBase + path, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(payload)
        });
        const data = await response.json();
        if (!response.ok || data.error) {
            throw new Error(data.error || "Request failed");
        }
        return data;
    }

    function renderReview() {
        if (!state.snapshot) {
            return;
        }
        els.projectTitle.textContent = state.snapshot.project.title;
        els.projectMeta.textContent = state.snapshot.assets.length + " assets";
        renderAssets();
        renderVersions();
        selectVersion(state.currentVersionId);
    }

    function renderAssets() {
        els.assetSelect.innerHTML = "";
        state.snapshot.assets.forEach(function (assetSnapshot) {
            const option = document.createElement("option");
            option.value = assetSnapshot.asset.id;
            option.textContent = assetSnapshot.asset.title;
            els.assetSelect.appendChild(option);
        });
        els.assetSelect.value = state.currentAssetId;
    }

    function renderVersions() {
        els.versionSelect.innerHTML = "";
        const asset = currentAsset();
        if (!asset) {
            return;
        }
        asset.versions.forEach(function (versionSnapshot) {
            const option = document.createElement("option");
            option.value = versionSnapshot.version.id;
            option.textContent = "v" + versionSnapshot.version.versionNum + " · " + versionSnapshot.version.filename;
            els.versionSelect.appendChild(option);
        });
        els.versionSelect.value = state.currentVersionId;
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
            return;
        }
        els.reviewVideo.src = apiBase + "/media?token=" + encodeURIComponent(token) + "&nonce=" + encodeURIComponent(state.nonce) + "&versionId=" + encodeURIComponent(state.currentVersionId);
        els.reviewVideo.load();
        renderComments();
        renderTimelineMarkers();
        resizeCanvas();
    }

    function currentAsset() {
        return state.snapshot.assets.find(function (assetSnapshot) {
            return assetSnapshot.asset.id === state.currentAssetId;
        }) || null;
    }

    function currentVersion() {
        const asset = currentAsset();
        if (!asset) {
            return null;
        }
        return asset.versions.find(function (versionSnapshot) {
            return versionSnapshot.version.id === state.currentVersionId;
        }) || null;
    }

    function commentsForCurrentVersion() {
        const version = currentVersion();
        return version ? version.comments : [];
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
            timeButton.textContent = formatTimeMS(comment.timecodeMs);
            const meta = document.createElement("span");
            meta.textContent = comment.authorName || "Reviewer";
            top.appendChild(timeButton);
            top.appendChild(meta);

            const body = document.createElement("p");
            body.textContent = comment.body;
            const actions = document.createElement("div");
            actions.className = "comment-actions";
            const badge = document.createElement("span");
            badge.className = "badge";
            badge.textContent = commentSnapshot.annotations.length + " annotations";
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
            return;
        }
        try {
            const comment = await post("/comment/create", reviewerPayload({
                token: token,
                nonce: state.nonce,
                versionId: state.currentVersionId,
                timecodeMs: state.capturedMS,
                body: els.commentBody.value
            }));
            if (state.draftShapes.length > 0) {
                await post("/annotation/create", reviewerPayload({
                    token: token,
                    nonce: state.nonce,
                    commentId: comment.id,
                    frameWidth: els.reviewVideo.videoWidth || els.annotationCanvas.clientWidth,
                    frameHeight: els.reviewVideo.videoHeight || els.annotationCanvas.clientHeight,
                    shapes: state.draftShapes
                }));
            }
            els.commentBody.value = "";
            state.activeCommentId = comment.id;
            state.draftShapes = [];
            await refreshSnapshot();
            seekToMS(comment.timecodeMs);
            showToast("Comment added");
        } catch (err) {
            showToast(err.message);
        }
    }

    async function createDecision(decision) {
        if (!state.currentVersionId) {
            return;
        }
        try {
            await post("/decision/create", reviewerPayload({
                token: token,
                nonce: state.nonce,
                versionId: state.currentVersionId,
                decision: decision,
                note: ""
            }));
            await refreshSnapshot();
            showToast(decision === "approved" ? "Approved" : "Changes requested");
        } catch (err) {
            showToast(err.message);
        }
    }

    function reviewerPayload(payload) {
        payload.authorName = localStorage.getItem("vr_reviewer_name") || els.reviewerName.value || "";
        payload.authorEmail = localStorage.getItem("vr_reviewer_email") || els.reviewerEmail.value || "";
        return payload;
    }

    async function refreshSnapshot() {
        const data = await get("/bootstrap?token=" + encodeURIComponent(token) + "&nonce=" + encodeURIComponent(state.nonce));
        state.snapshot = data.snapshot;
        renderReview();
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
        seekToMS(commentSnapshot.comment.timecodeMs);
        renderComments();
    }

    function renderTimelineMarkers() {
        els.timelineMarkers.innerHTML = "";
        const duration = els.reviewVideo.duration;
        if (!Number.isFinite(duration) || duration <= 0) {
            return;
        }
        commentsForCurrentVersion().forEach(function (commentSnapshot) {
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
        if (document.activeElement !== els.commentBody) {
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
        state.drawingMode = !state.drawingMode;
        els.annotationTools.classList.toggle("hidden", !state.drawingMode);
        els.annotationCanvas.classList.toggle("drawing", state.drawingMode);
        els.drawToggleBtn.classList.toggle("active", state.drawingMode);
    }

    function resizeCanvas() {
        const rect = els.annotationCanvas.getBoundingClientRect();
        els.annotationCanvas.width = Math.max(1, Math.round(rect.width));
        els.annotationCanvas.height = Math.max(1, Math.round(rect.height));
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
        ctx.strokeStyle = shape.color || "#38bdf8";
        ctx.fillStyle = shape.color || "#38bdf8";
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
