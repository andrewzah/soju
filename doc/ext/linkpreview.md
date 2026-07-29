---
title: The Linkpreview ISUPPORT token
layout: spec
work-in-progress: true
copyrights:
  - name: "Markus Cisler"
    period: "2026"
---

# linkpreview

This is a work-in-progress specification.

## Motivation

Users share links in IRC channels.
For convenience modern chat apps implement link previews, which fetch metadata about the linked page and display it inline.

(Soju) clients currently have no standardized way to display rich previews of those links without fetching the target URLs themselves.
Direct fetching from clients has downsides:

- every client must implement its own fetching and parsing logic
- every client must fetch the same URL independently
- it leaks the user's IP address to the linked server, which can be a privacy concern

Centralizing this in a capability of the bouncer would solve the problems above.

## Architecture

This specification introduces the `soju.im/LINKPREVIEW` ISUPPORT token.

Its value MUST be a URI and SHOULD use the `https` scheme.
Clients MUST ignore tokens with a URI scheme they don't support.
Clients MUST refuse to use unencrypted URI transports (such as plain `http`) if the IRC connection is encrypted (e.g. via TLS).

### Authentication

Clients SHOULD authenticate their HTTP requests with the same credentials used on the IRC connection (e.g. HTTP Basic for SASL PLAIN, HTTP Bearer for SASL OAUTHBEARER).
Servers MAY reject unauthenticated requests.

### Requesting a link preview

The advertised URI is an [oEmbed] provider endpoint.
Clients can fetch a preview for a URL by sending a GET request to the endpoint following the [oEmbed] consumer request scheme.

The `url` parameter value MUST be a valid, percent-encoded URI.

Clients SHOULD avoid requesting previews for URLs that do not use the `http` or `https` schemes.

Clients SHOULD debounce or deduplicate preview requests when multiple messages contain the same URL in a short time period.

### Response

The response is a standard [oEmbed] response.
Servers MUST support the JSON response format.
Servers MAY support the XML response format.
External URLs like the `thumbnail_url` MUST be proxied through the server to avoid leaking the client's IP address.

### Error handling

If the server cannot fetch or parse the target URL, it SHOULD reply with an appropriate HTTP status code:

- `400 Bad Request` if the `url` parameter is missing or invalid.
- `404 Not Found` if the target URL could not be fetched or returned a non-success status.
- `415 Unsupported Media Type` if the target URL points to a resource the server cannot generate a preview for.
- `500 Internal Server Error` if the server encountered an error while fetching the target URL.

Clients SHOULD gracefully handle other common HTTP status codes and SHOULD NOT display an error to the user when a preview is unavailable.

[oEmbed]: https://oembed.com/

## Implementation considerations

Servers SHOULD implement caching of fetched previews to reduce load on external servers.

Servers SHOULD enforce a maximum response size when fetching external resources to avoid excessive resource consumption.

Servers SHOULD set a reasonable timeout when fetching external resources.

Servers SHOULD follow HTTP redirects when fetching the target URL, up to a reasonable limit.

Servers MUST NOT follow redirects to private or loopback IP addresses to prevent server-side request forgery (SSRF).

[oembed-proxy] is a standalone oEmbed provider that can be used as the link preview endpoint.

[oembed-proxy]: https://codeberg.org/emersion/oembed-proxy

## Examples

Example ISUPPORT token:

    :irc.example.org 005 alice soju.im/LINKPREVIEW=https://irc.example.org/linkpreview

Example GET request:

    GET /linkpreview?url=https%3A%2F%2Fexample.com%2Farticle HTTP/1.1
    Host: irc.example.org
    Accept: application/json
    Authorization: Basic YWxpY2U6cGFzc3dvcmQ=

Example response for a link:

    HTTP/1.1 200 OK
    Content-Type: application/json

    {
      "type": "link",
      "version": "1.0",
      "title": "Example Article",
      "description": "An interesting article about IRC.",
      "thumbnail_url": "https://example.com/thumbnail.jpg",
	  "thumbnail_width": 300,
	  "thumbnail_height": 200
    }

Example response for a video:

    HTTP/1.1 200 OK
    Content-Type: application/json

    {
      "type": "video",
      "version": "1.0",
      "title": "Rick Astley - Never Gonna Give You Up",
      "provider_name": "YouTube",
      "provider_url": "https://www.youtube.com/",
      "thumbnail_url": "https://i.ytimg.com/vi/dQw4w9WgXcQ/maxresdefault.jpg",
      "thumbnail_width": 1280,
      "thumbnail_height": 720,
      "html": "<iframe width=\"480\" height=\"270\" src=\"https://www.youtube.com/embed/dQw4w9WgXcQ\" frameborder=\"0\" allowfullscreen></iframe>",
      "width": 480,
      "height": 270
    }

Example error response:

    HTTP/1.1 404 Not Found
    Content-Type: application/json

    {"error": "could not fetch URL"}
