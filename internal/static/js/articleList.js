(function () {
  "use strict";

  var articleContent = document.getElementById("articleContent");
  if (!articleContent) {
    return;
  }

  var articleAPI = "/api/v1/articles";
  var accessToken;
  var accessTokenExpiresAt = 0;
  document.addEventListener("click", handleClick);
  document.addEventListener("submit", handleSubmit);

  function handleClick(event) {
    if (event.target instanceof HTMLDialogElement && event.target.open) {
      event.target.close();
      return;
    }
    var button = event.target.closest("button[data-action]");
    if (!button) {
      return;
    }

    var action = button.dataset.action;
    if (action === "show-create") {
      var createButton = document.getElementById("showCreatePaneButton");
      var createPane = document.getElementById("createArticlePane");
      createButton.hidden = !createButton.hidden;
      createPane.hidden = !createPane.hidden;
      createButton.setAttribute("aria-expanded", String(!createPane.hidden));
      if (!createPane.hidden) {
        createPane.querySelector('[name="title"]').focus();
      }
      return;
    }

    if (action === "toggle-edit") {
      var articleID = button.dataset.articleId;
      var article = document.getElementById("article" + articleID);
      var editPane = document.getElementById("edit" + articleID);
      var editButton = document.getElementById("showEditButton" + articleID);
      var deleteButton = document.getElementById("deleteArticle" + articleID);
      article.hidden = !article.hidden;
      editPane.hidden = !editPane.hidden;
      editButton.hidden = !editPane.hidden;
      deleteButton.hidden = !editPane.hidden;
      editButton.setAttribute("aria-expanded", String(!editPane.hidden));
      if (!editPane.hidden) {
        editPane.querySelector('[name="title"]').focus();
      }
      return;
    }

    if (action === "show-delete") {
      document.getElementById("deleteDialog" + button.dataset.articleId).showModal();
      return;
    }

    if (action === "close-delete") {
      document.getElementById("deleteDialog" + button.dataset.articleId).close();
      return;
    }

    if (action === "refresh-list") {
      window.location.reload();
      return;
    }

    if (action === "confirm-delete") {
      event.preventDefault();
      deleteArticle(button.dataset.articleId, button);
      return;
    }

    if (action === "native-submit") {
      var form = button.closest("form");
      form.dataset.nativeSubmit = "true";
      form.requestSubmit();
    }
  }

  function handleSubmit(event) {
    var form = event.target;
    if (form.id !== "createArticlePane" && !form.matches(".article-edit-form")) {
      return;
    }

    if (form.dataset.nativeSubmit === "true") {
      delete form.dataset.nativeSubmit;
      return;
    }

    event.preventDefault();
    submitArticleForm(form);
  }

  async function submitArticleForm(form) {
    if (form.dataset.submitting === "true") {
      return;
    }

    var isNewArticle = form.id === "createArticlePane";
    var articleID = form.dataset.articleId;
    var controls = Array.from(form.querySelectorAll("button, input[type=submit]"));
    var status = document.getElementById("articleStatus");
    form.dataset.submitting = "true";
    controls.forEach(function (control) {
      control.disabled = true;
    });
    setStatus(status, isNewArticle ? "正在新增文章…" : "正在儲存文章…", false);

    try {
      var token = await getAccessToken();
    } catch (error) {
      if (!error.authExpired) {
        setStatus(status, "無法取得 API 登入憑證。你可以使用一般表單提交。", true);
        showNativeFallback(form);
      }
      finishFormSubmission(form, controls);
      return;
    }

    try {
      var response = await apiRequest(isNewArticle ? articleAPI : articleAPI + "/" + encodeURIComponent(articleID), {
        method: isNewArticle ? "POST" : "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title: form.elements.title.value,
          content: form.elements.content.value
        })
      }, token);

      if (response.status === 401) {
        invalidateAccessToken();
        try {
          token = await getAccessToken();
        } catch (error) {
          error.requestRejected = true;
          throw error;
        }
        response = await apiRequest(isNewArticle ? articleAPI : articleAPI + "/" + encodeURIComponent(articleID), {
          method: isNewArticle ? "POST" : "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            title: form.elements.title.value,
            content: form.elements.content.value
          })
        }, token);
      }

      if (response.status === 401) {
        showExpiredSession(status);
        return;
      }
      if (!response.ok) {
        if (response.status >= 500) {
          setStatus(status, "伺服器無法確認是否已儲存文章。請先重新整理文章列表確認結果，再決定是否重試。", true);
          showRefreshButton(status);
          return;
        }
        setStatus(status, await responseError(response, "無法儲存文章，請檢查內容後再試一次。"), true);
        return;
      }

      var message = isNewArticle ? "文章已新增。" : "文章已儲存。";
      setStatus(status, message, false);
      try {
        await refreshArticleContent();
      } catch (error) {
        setStatus(status, message + "請重新整理頁面查看最新列表。", false);
        showRefreshButton(status);
        return;
      }
      setStatus(document.getElementById("articleStatus"), message, false);
    } catch (error) {
      if (error.authExpired) {
        return;
      }
      if (error.requestRejected) {
        setStatus(status, "API 憑證暫時無法更新。文章尚未送出，你可以使用一般表單提交。", true);
        showNativeFallback(form);
        return;
      }
      setStatus(status, "送出狀態無法確認。請先重新整理文章列表確認結果，再決定是否重試。", true);
      showRefreshButton(status);
    } finally {
      finishFormSubmission(form, controls);
    }
  }

  async function deleteArticle(articleID, button) {
    if (button.disabled) {
      return;
    }

    var status = document.getElementById("articleStatus");
    var dialog = document.getElementById("deleteDialog" + articleID);
    button.disabled = true;
    try {
      try {
        var token = await getAccessToken();
      } catch (error) {
        if (!error.authExpired) {
          setStatus(status, "無法取得 API 登入憑證。你可以使用一般表單提交。", true);
          showNativeFallback(button.closest("form"));
        }
        return;
      }

      var response = await apiRequest(articleAPI + "/" + encodeURIComponent(articleID), { method: "DELETE" }, token);
      if (response.status === 401) {
        invalidateAccessToken();
        try {
          token = await getAccessToken();
        } catch (error) {
          error.requestRejected = true;
          throw error;
        }
        response = await apiRequest(articleAPI + "/" + encodeURIComponent(articleID), { method: "DELETE" }, token);
      }
      if (response.status === 401) {
        showExpiredSession(status);
        return;
      }
      if (!response.ok) {
        if (response.status >= 500) {
          setStatus(status, "伺服器無法確認是否已刪除文章。請先重新整理文章列表確認結果，再決定是否重試。", true);
          showRefreshButton(status);
          return;
        }
        setStatus(status, await responseError(response, "無法刪除文章，請稍後再試。"), true);
        return;
      }

      dialog.close();
      var article = document.getElementById("article-row-" + articleID);
      if (article) {
        article.remove();
      }
      setStatus(status, "文章已刪除。", false);
      refreshArticleContent().catch(function () {
        setStatus(document.getElementById("articleStatus"), "文章已刪除。請重新整理頁面確認最新列表。", false);
        showRefreshButton(document.getElementById("articleStatus"));
      });
    } catch (error) {
      if (error.authExpired) {
        return;
      }
      if (error.requestRejected) {
        setStatus(status, "API 憑證暫時無法更新。刪除請求尚未送出，你可以使用一般表單提交。", true);
        showNativeFallback(button.closest("form"));
        return;
      }
      setStatus(status, "送出狀態無法確認。請重新整理文章列表確認結果，再決定是否重試。", true);
      showRefreshButton(status);
    } finally {
      button.disabled = false;
    }
  }

  async function apiRequest(url, options, token) {
    var headers = new Headers(options.headers || {});
    headers.set("Authorization", "Bearer " + token);
    return fetch(url, Object.assign({}, options, {
      headers: headers,
      credentials: "same-origin",
      cache: "no-store"
    }));
  }

  async function getAccessToken() {
    if (accessToken && Date.now() < accessTokenExpiresAt) {
      return accessToken;
    }
    invalidateAccessToken();
    var response = await fetch("/api/v1/token", {
      credentials: "same-origin",
      cache: "no-store",
      headers: { "Accept": "application/json" }
    });
    if (!response.ok) {
      if (response.status === 401) {
        showExpiredSession(document.getElementById("articleStatus"));
        var expired = new Error("The web session has expired");
        expired.authExpired = true;
        throw expired;
      }
      throw new Error("Could not obtain an API access token");
    }
    var tokenResponse = await response.json();
    if (!tokenResponse.access_token || tokenResponse.token_type !== "Bearer") {
      throw new Error("The API access token response was invalid");
    }
    if (!Number.isFinite(tokenResponse.expires_in) || tokenResponse.expires_in < 1) {
      throw new Error("The API access token expiry was invalid");
    }
    accessToken = tokenResponse.access_token;
    accessTokenExpiresAt = Date.now() + Math.max(0, tokenResponse.expires_in - 30) * 1000;
    return accessToken;
  }

  function invalidateAccessToken() {
    accessToken = undefined;
    accessTokenExpiresAt = 0;
  }

  async function responseError(response, fallback) {
    try {
      var body = await response.json();
      return typeof body.error === "string" && body.error ? body.error : fallback;
    } catch (error) {
      return fallback;
    }
  }

  async function refreshArticleContent() {
    var response = await fetch(window.location.pathname + window.location.search, {
      credentials: "same-origin",
      cache: "no-store"
    });
    if (!response.ok || response.redirected) {
      throw new Error("Could not refresh the article list");
    }

    var html = await response.text();
    var newDocument = new DOMParser().parseFromString(html, "text/html");
    var replacement = newDocument.getElementById("articleContent");
    if (!replacement) {
      throw new Error("The refreshed article list is unavailable");
    }

    var csrfInput = document.querySelector('input[name="_csrf"]');
    if (csrfInput) {
      replacement.querySelectorAll("form").forEach(function (form) {
        if (!form.querySelector('input[name="_csrf"]')) {
          var replacementToken = csrfInput.cloneNode();
          replacementToken.value = csrfInput.value;
          form.appendChild(replacementToken);
        }
      });
    }
    articleContent.replaceWith(replacement);
    articleContent = replacement;
  }

  function showNativeFallback(form) {
    var button = form.querySelector('[data-action="native-submit"]');
    if (button) {
      button.hidden = false;
    }
  }

  function showRefreshButton(status) {
    if (!status) {
      return;
    }
    var button = document.createElement("button");
    button.type = "button";
    button.className = "pure-button article-refresh-button";
    button.dataset.action = "refresh-list";
    button.textContent = "重新整理文章列表";
    status.appendChild(document.createTextNode(" "));
    status.appendChild(button);
  }

  function finishFormSubmission(form, controls) {
    if (!form.isConnected) {
      return;
    }
    delete form.dataset.submitting;
    controls.forEach(function (control) {
      control.disabled = false;
    });
  }

  function showExpiredSession(status) {
    setStatus(status, "登入已逾期，即將回到登入頁面。", true);
    window.setTimeout(function () {
      window.location.assign("/login");
    }, 1000);
  }

  function setStatus(status, message, isError) {
    if (!status) {
      return;
    }
    status.textContent = message;
    status.classList.toggle("article-status-error", isError);
    status.hidden = !message;
  }
})();
