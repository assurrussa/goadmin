package main

import (
	"bytes"
	"context"
	"fmt"
	"html/template"

	"github.com/gofiber/fiber/v3"

	"github.com/assurrussa/goadmin/host"
)

var remoteImagePageTemplate = template.Must(template.New("remote-image").Parse(`<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Transfer a draft product image</title>
<main>
<h1>Transfer a draft product image</h1>
<p>Choose the original {{.MIME}} image for draft {{.ProductID}}. Expected size {{.Size}} bytes.</p>
<form id="image-transfer" data-size="{{.Size}}" data-mime="{{.MIME}}" data-sha="{{.SHA}}">
<label>Original image <input type="file" accept="{{.MIME}}" required></label>
<button type="submit">Upload image</button>
</form>
<p id="transfer-status" role="status"></p>
</main>
<script src="/agent/product-image-transfer/client.js" defer></script>
</html>`))

func (h remoteImageTransfer) page(c fiber.Ctx, _ context.Context, _ host.Actor, intent remoteImageIntent) error {
	c.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	c.Set(fiber.HeaderContentType, "text/html; charset=utf-8")
	var body bytes.Buffer
	if err := remoteImagePageTemplate.Execute(&body, struct {
		ProductID, Size int64
		MIME, SHA       string
	}{ProductID: intent.productID, Size: intent.size, MIME: intent.mime, SHA: intent.sha}); err != nil {
		return fmt.Errorf("render remote image handoff: %w", err)
	}
	return c.Send(body.Bytes())
}

const remoteImageBrowserScript = `"use strict";
const form = document.querySelector("#image-transfer");
const statusText = document.querySelector("#transfer-status");
const intent = location.pathname;
const expectedSize = Number(form.dataset.size);
const version = { "Tus-Resumable": "1.0.0" };
const wait = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));

async function request(path, method = "GET", headers = {}, body) {
  const result = await fetch(path, {
    method, body, headers: { Accept: "application/json", ...headers },
    credentials: "same-origin", cache: "no-store", redirect: "error",
  });
  if (result.status === 404) throw new Error("The transfer expired or access was revoked. Ask the agent to prepare a new transfer.");
  if (result.status === 422) throw new Error("The server rejected the image contents. Ask the agent to prepare a new transfer.");
  if (result.status === 429) throw new Error("The server is validating another image. Retry with the same original image.");
  if (!result.ok) throw new Error("The request failed. You can choose the same original image and retry.");
  return result;
}

async function finish(result) {
  for (let attempt = 0; result.status === "processing" && attempt < 30; attempt++) {
    statusText.textContent = "Upload verified. Waiting for private file processing.";
    await wait(1000);
    result = await (await request(intent + "/status")).json();
  }
  if (result.status === "ready") {
    statusText.textContent = "Image ready. Give file ID " + result.file_id + " to the agent to attach it. SHA-256 " + result.sha256;
  } else if (["image_mismatch", "invalid_image"].includes(result.status)) {
    statusText.textContent = "The server rejected the image contents. Ask the agent to prepare a new transfer.";
  } else if (result.status === "failed") {
    statusText.textContent = "Private file processing failed. Ask the agent to prepare a new transfer.";
  } else {
    statusText.textContent = "File " + result.file_id + " is still processing. Refresh this page before attaching it.";
  }
}

async function existing() {
  const result = await (await request(intent + "/status")).json();
  if (result.status === "awaiting_upload") return false;
  await finish(result);
  return true;
}

form.addEventListener("submit", async event => {
  event.preventDefault();
  const file = form.querySelector("input").files[0];
  const button = form.querySelector("button");
  if (!file || file.size !== expectedSize || (file.type && file.type !== form.dataset.mime)) {
    statusText.textContent = "Choose the original image with the expected type and size.";
    return;
  }
  button.disabled = true;
  statusText.textContent = "Verifying the original image.";
  try {
    if (!crypto.subtle) throw new Error("Open the transfer over HTTPS to verify its SHA-256.");
    const digest = await crypto.subtle.digest("SHA-256", await file.arrayBuffer());
    const hex = Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, "0")).join("");
    if (hex !== form.dataset.sha) throw new Error("This image has a different SHA-256. Choose the original file.");
    if (await existing()) return;
    // Render a native admin page to refresh its signed, session-bound CSRF proof.
    const profile = await fetch("/auth/profile/settings", { credentials: "same-origin", cache: "no-store", redirect: "error" });
    if (!profile.ok) throw new Error("Sign in to GoAdmin again and reopen this page.");
    const token = document.cookie.split("; ").find(part => part.startsWith("csrf_token="))?.slice("csrf_token=".length);
    if (!token) throw new Error("Sign in to GoAdmin again and reopen this page.");
    const headers = { ...version, "X-CSRF-Token": decodeURIComponent(token) };
    await request(intent, "POST", { ...headers, "Upload-Length": String(file.size) });
    const target = intent + "/tus";
    const current = await request(target, "HEAD", version);
    let offset = Number(current.headers.get("Upload-Offset"));
    if (!Number.isSafeInteger(offset) || offset < 0 || offset > file.size) throw new Error("The server returned an invalid upload offset.");
    while (offset < file.size) {
      const next = Math.min(offset + 1048576, file.size);
      const part = await request(target, "PATCH", {
        ...headers, "Content-Type": "application/offset+octet-stream", "Upload-Offset": String(offset),
      }, file.slice(offset, next));
      if (Number(part.headers.get("Upload-Offset")) !== next) throw new Error("The server did not accept the complete chunk. Retry to resume the transfer.");
      offset = next;
      statusText.textContent = "Uploaded " + offset + " of " + file.size + " bytes.";
    }
    const result = await (await request(target + "/complete", "POST", headers)).json();
    await finish(result);
  } catch (error) {
    statusText.textContent = error.message || "The transfer was interrupted. Retry with the original image.";
  } finally {
    button.disabled = false;
  }
});

existing().catch(error => { statusText.textContent = error.message; });
`
