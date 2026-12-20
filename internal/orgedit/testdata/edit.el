;;; edit.el --- orgedit の正解を Emacs の org で作る -*- lexical-binding: t -*-

;; 差分テストが渡す操作の前に読み込む。時刻を固定し、ID の見出
;; しへ移る補助を用意する。操作の後は edit-finish で全バッファを保存する。

(require 'org)
(require 'org-id)


;; nix のサンドボックスはロケールが UTF-8 でなく、保存時に文字コードを尋ね
;; て止まるので固定する
(set-language-environment "UTF-8")
(prefer-coding-system 'utf-8-unix)
(setq-default buffer-file-coding-system 'utf-8-unix)
(setq file-name-coding-system 'utf-8)

(setq make-backup-files nil
      create-lockfiles nil
      auto-save-default nil
      org-id-locations-file (expand-file-name "org-id-locations" temporary-file-directory))

(defvar edit-time (encode-time (list 0 8 21 16 11 2026 nil nil t))
  "操作の時刻。Go 側の Env.Now と揃える。")

(advice-add 'current-time :override (lambda () edit-time))
(advice-add 'format-time-string :around
            (lambda (orig format &optional time zone)
              (funcall orig format (or time edit-time) (or zone t))))

(defvar edit-ids nil
  "org-id-new が返す ID の列。Go 側の Env.NewID と揃える。")

(advice-add 'org-id-new :override (lambda (&optional _prefix) (pop edit-ids)))

(defun edit-goto-id (file id)
  "FILE を開き、:ID: が ID の見出しへ移る。"
  (find-file file)
  (goto-char (point-min))
  (unless (re-search-forward
           (concat "^[ \t]*:ID:[ \t]+" (regexp-quote id) "[ \t]*$") nil t)
    (error "ID %s が %s に無い" id file))
  (org-back-to-heading t))

(defun edit-set-tags (file id tags)
  "FILE の ID の見出しのタグを org-set-tags で TAGS にする。"
  (edit-goto-id file id)
  (org-set-tags tags))

(defun edit-finish ()
  "開いた全バッファを保存する。"
  (save-some-buffers t))

;;; edit.el ends here
