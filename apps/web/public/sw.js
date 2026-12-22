// HRIS Web Push service worker (BR43, BR44, BR47). Plain JavaScript, scope "/".
// It handles three events only. It has no network handler, no stored responses, and no import, and it calls no API.
// The page owns all state: this file shows a notification, opens a page, and tells open windows to check the subscription.
"use strict";

var GENERIC_TITLE = "Ada notifikasi baru di HRIS";
var ICON = "/logo192.png";

// A payload is trusted only as text of a visible notification. Anything else gives the generic notification (AC66).
function readPayload(event) {
  try {
    var payload = event.data ? event.data.json() : null;
    if (payload === null || typeof payload !== "object" || payload.v !== 1) return null;
    if (typeof payload.title !== "string" || payload.title === "") return null;
    return payload;
  } catch (error) {
    return null;
  }
}

// An in-app path starts with one "/". Whatever else could leave the origin gives "/" (AC67, AB11).
// A backslash or a control character can turn "/x" into another host after URL parsing, so any of them refuses the link.
function safeLink(link) {
  if (typeof link !== "string" || link.charAt(0) !== "/") return "/";
  var second = link.charAt(1);
  if (second === "/" || second === "\\") return "/";
  for (var i = 0; i < link.length; i += 1) {
    var code = link.charCodeAt(i);
    if (code === 92 || code < 32 || code === 127) return "/";
  }
  return link;
}

function openWindows() {
  return self.clients.matchAll({ type: "window", includeUncontrolled: true }).then(function (windows) {
    return windows.filter(function (client) {
      try {
        return new URL(client.url).origin === self.location.origin;
      } catch (error) {
        return false;
      }
    });
  });
}

self.addEventListener("push", function (event) {
  var payload = readPayload(event);
  var title = payload ? payload.title : GENERIC_TITLE;
  var options = { icon: ICON, data: { link: payload && typeof payload.link === "string" ? payload.link : "/" } };
  if (payload && typeof payload.body === "string") options.body = payload.body;
  // Every push shows one visible notification (no silent push).
  event.waitUntil(self.registration.showNotification(title, options));
});

self.addEventListener("notificationclick", function (event) {
  event.notification.close();
  var link = safeLink(event.notification.data && event.notification.data.link);
  event.waitUntil(
    openWindows().then(function (windows) {
      if (windows.length === 0) return self.clients.openWindow(link);
      var target = windows[0];
      // The page checks the path again before it navigates.
      return target.focus().then(function () {
        target.postMessage({ type: "navigate", link: link });
      });
    }),
  );
});

self.addEventListener("pushsubscriptionchange", function (event) {
  // The page runs the shell-load steps again. This file calls no API.
  event.waitUntil(
    openWindows().then(function (windows) {
      windows.forEach(function (client) {
        client.postMessage({ type: "resync" });
      });
    }),
  );
});
