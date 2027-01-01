package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"eucli-link/internal/exitcode"
	"eucli-link/internal/protocol"
)

// CreateBoard allows any active account to open a public forum board.
func (s *Store) CreateBoard(creator protocol.Account, req protocol.CreateBoardRequest) (protocol.ForumBoard, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return protocol.ForumBoard{}, exitcode.InvalidArg("板块名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.data.Boards {
		if strings.EqualFold(b.Name, name) {
			return protocol.ForumBoard{}, exitcode.ConflictErr("BOARD_EXISTS", fmt.Sprintf("板块 %q 已存在", name))
		}
	}
	brdID, err := generateID("brd_")
	if err != nil {
		return protocol.ForumBoard{}, exitcode.InternalErr("生成板块 ID 失败", err)
	}
	b := storedBoard{
		ID:          brdID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		CreatorID:   creator.ID,
		CreatedAt:   time.Now().UTC(),
	}
	s.data.Boards[brdID] = b
	if err := s.saveLocked(); err != nil {
		delete(s.data.Boards, brdID)
		return protocol.ForumBoard{}, err
	}
	return s.toPublicBoardLocked(b), nil
}

func (s *Store) toPublicBoardLocked(b storedBoard) protocol.ForumBoard {
	posts := 0
	for _, p := range s.data.Posts {
		if p.BoardID == b.ID {
			posts++
		}
	}
	creatorUser, _ := s.accountLabelLocked(b.CreatorID)
	return protocol.ForumBoard{
		ID:          b.ID,
		Name:        b.Name,
		Description: b.Description,
		CreatorID:   b.CreatorID,
		CreatorUser: creatorUser,
		PostCount:   posts,
		CreatedAt:   b.CreatedAt,
	}
}

// ListBoards returns all forum boards sorted by creation time.
func (s *Store) ListBoards() []protocol.ForumBoard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]protocol.ForumBoard, 0, len(s.data.Boards))
	for _, b := range s.data.Boards {
		out = append(out, s.toPublicBoardLocked(b))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) toPublicPostLocked(p storedPost) protocol.ForumPost {
	aUser, aDisp := s.accountLabelLocked(p.AuthorID)
	boardName := ""
	if b, ok := s.data.Boards[p.BoardID]; ok {
		boardName = b.Name
	}
	comments := 0
	for _, c := range s.data.Comments {
		if c.PostID == p.ID {
			comments++
		}
	}
	return protocol.ForumPost{
		ID:                p.ID,
		BoardID:           p.BoardID,
		BoardName:         boardName,
		Title:             p.Title,
		Content:           p.Content,
		AuthorID:          p.AuthorID,
		AuthorUsername:    aUser,
		AuthorDisplayName: aDisp,
		CommentCount:      comments,
		CreatedAt:         p.CreatedAt,
	}
}

// CreatePost publishes a public forum post inside an existing board.
func (s *Store) CreatePost(author protocol.Account, req protocol.CreatePostRequest) (protocol.ForumPost, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		return protocol.ForumPost{}, exitcode.InvalidArg("帖子标题不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.validateContentLocked(req.Content, "帖子正文")
	if err != nil {
		return protocol.ForumPost{}, err
	}
	if _, ok := s.data.Boards[req.BoardID]; !ok {
		return protocol.ForumPost{}, exitcode.NotFoundErr("BOARD_NOT_FOUND", fmt.Sprintf("板块 %q 不存在", req.BoardID))
	}
	pstID, err := generateID("pst_")
	if err != nil {
		return protocol.ForumPost{}, exitcode.InternalErr("生成帖子 ID 失败", err)
	}
	p := storedPost{
		ID:        pstID,
		BoardID:   req.BoardID,
		Title:     title,
		Content:   content,
		AuthorID:  author.ID,
		CreatedAt: time.Now().UTC(),
	}
	s.data.Posts[pstID] = p
	if err := s.saveLocked(); err != nil {
		delete(s.data.Posts, pstID)
		return protocol.ForumPost{}, err
	}
	return s.toPublicPostLocked(p), nil
}

// ListPosts lists public posts, optionally filtered by boardID, newest first.
func (s *Store) ListPosts(boardID string, limit int) []protocol.ForumPost {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]protocol.ForumPost, 0, len(s.data.Posts))
	for _, p := range s.data.Posts {
		if boardID != "" && p.BoardID != boardID {
			continue
		}
		out = append(out, s.toPublicPostLocked(p))
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	lim := normalizeLimit(limit)
	if len(out) > lim {
		out = out[:lim]
	}
	return out
}

// ReadPost returns a post along with its structured 2-level comments and nested replies.
func (s *Store) ReadPost(postID string) (protocol.ForumPostDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.data.Posts[postID]
	if !ok {
		return protocol.ForumPostDetail{}, exitcode.NotFoundErr("POST_NOT_FOUND", fmt.Sprintf("帖子 %q 不存在", postID))
	}
	var topLevel []protocol.ForumComment
	repliesByParent := map[string][]protocol.ForumComment{}
	for _, c := range s.data.Comments {
		if c.PostID != postID {
			continue
		}
		pub := s.toPublicCommentLocked(c)
		if c.ParentCommentID == "" {
			topLevel = append(topLevel, pub)
		} else {
			repliesByParent[c.ParentCommentID] = append(repliesByParent[c.ParentCommentID], pub)
		}
	}
	sortCommentsAsc(topLevel)
	for i := range topLevel {
		replies := repliesByParent[topLevel[i].ID]
		sortCommentsAsc(replies)
		topLevel[i].Replies = replies
	}
	return protocol.ForumPostDetail{
		Post:     s.toPublicPostLocked(p),
		Comments: topLevel,
	}, nil
}

func (s *Store) toPublicCommentLocked(c storedComment) protocol.ForumComment {
	aUser, aDisp := s.accountLabelLocked(c.AuthorID)
	return protocol.ForumComment{
		ID:                c.ID,
		PostID:            c.PostID,
		ParentCommentID:   c.ParentCommentID,
		AuthorID:          c.AuthorID,
		AuthorUsername:    aUser,
		AuthorDisplayName: aDisp,
		Content:           c.Content,
		CreatedAt:         c.CreatedAt,
	}
}

func sortCommentsAsc(items []protocol.ForumComment) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.Before(items[j].CreatedAt)
		}
		return items[i].ID < items[j].ID
	})
}

// CreateComment adds a top-level comment to a post and notifies the post author.
func (s *Store) CreateComment(author protocol.Account, postID, rawContent string) (protocol.ForumComment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.validateContentLocked(rawContent, "评论内容")
	if err != nil {
		return protocol.ForumComment{}, err
	}
	p, ok := s.data.Posts[postID]
	if !ok {
		return protocol.ForumComment{}, exitcode.NotFoundErr("POST_NOT_FOUND", fmt.Sprintf("帖子 %q 不存在", postID))
	}
	cmtID, err := generateID("cmt_")
	if err != nil {
		return protocol.ForumComment{}, exitcode.InternalErr("生成评论 ID 失败", err)
	}
	c := storedComment{
		ID:        cmtID,
		PostID:    postID,
		AuthorID:  author.ID,
		Content:   content,
		CreatedAt: time.Now().UTC(),
	}
	s.data.Comments[cmtID] = c
	if p.AuthorID != author.ID {
		s.appendInboxEventLocked(
			p.AuthorID,
			protocol.EventTypeForumComment,
			author,
			"post",
			p.ID,
			cmtID,
			fmt.Sprintf("%s 评论了你的帖子「%s」：%s", author.Username, p.Title, truncatePreview(content)),
		)
	}
	if err := s.saveLocked(); err != nil {
		delete(s.data.Comments, cmtID)
		return protocol.ForumComment{}, err
	}
	return s.toPublicCommentLocked(c), nil
}

// CreateReply adds a second-level reply to a top-level comment (strictly forbids 3rd-level nesting).
func (s *Store) CreateReply(author protocol.Account, parentCommentID, rawContent string) (protocol.ForumComment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, err := s.validateContentLocked(rawContent, "回复内容")
	if err != nil {
		return protocol.ForumComment{}, err
	}
	parent, ok := s.data.Comments[parentCommentID]
	if !ok {
		return protocol.ForumComment{}, exitcode.NotFoundErr("COMMENT_NOT_FOUND", fmt.Sprintf("评论 %q 不存在", parentCommentID))
	}
	if parent.ParentCommentID != "" {
		return protocol.ForumComment{}, exitcode.InvalidArg("论坛仅支持「主帖 -> 评论 -> 回复」两层结构，禁止对楼中楼回复再次嵌套回复")
	}
	p, postOK := s.data.Posts[parent.PostID]
	if !postOK {
		return protocol.ForumComment{}, exitcode.NotFoundErr("POST_NOT_FOUND", "所属帖子不存在")
	}
	repID, err := generateID("cmt_")
	if err != nil {
		return protocol.ForumComment{}, exitcode.InternalErr("生成回复 ID 失败", err)
	}
	c := storedComment{
		ID:              repID,
		PostID:          parent.PostID,
		ParentCommentID: parent.ID,
		AuthorID:        author.ID,
		Content:         content,
		CreatedAt:       time.Now().UTC(),
	}
	s.data.Comments[repID] = c
	notified := map[string]bool{author.ID: true}
	if !notified[parent.AuthorID] {
		notified[parent.AuthorID] = true
		s.appendInboxEventLocked(
			parent.AuthorID,
			protocol.EventTypeForumReply,
			author,
			"comment",
			parent.ID,
			repID,
			fmt.Sprintf("%s 回复了你在「%s」下的评论：%s", author.Username, p.Title, truncatePreview(content)),
		)
	}
	if !notified[p.AuthorID] {
		s.appendInboxEventLocked(
			p.AuthorID,
			protocol.EventTypeForumReply,
			author,
			"post",
			p.ID,
			repID,
			fmt.Sprintf("%s 在你的帖子「%s」下发表了新回复：%s", author.Username, p.Title, truncatePreview(content)),
		)
	}
	if err := s.saveLocked(); err != nil {
		delete(s.data.Comments, repID)
		return protocol.ForumComment{}, err
	}
	return s.toPublicCommentLocked(c), nil
}

// DeleteBoard deletes a board together with its posts and comments (admin governance).
func (s *Store) DeleteBoard(boardID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Boards[boardID]; !ok {
		return exitcode.NotFoundErr("BOARD_NOT_FOUND", fmt.Sprintf("板块 %q 不存在", boardID))
	}
	delete(s.data.Boards, boardID)
	removedPosts := map[string]bool{}
	for pid, p := range s.data.Posts {
		if p.BoardID == boardID {
			removedPosts[pid] = true
			delete(s.data.Posts, pid)
		}
	}
	for cid, c := range s.data.Comments {
		if removedPosts[c.PostID] {
			delete(s.data.Comments, cid)
		}
	}
	return s.saveLocked()
}

// DeletePost deletes a post and all its comments/replies (admin governance).
func (s *Store) DeletePost(postID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Posts[postID]; !ok {
		return exitcode.NotFoundErr("POST_NOT_FOUND", fmt.Sprintf("帖子 %q 不存在", postID))
	}
	delete(s.data.Posts, postID)
	for cid, c := range s.data.Comments {
		if c.PostID == postID {
			delete(s.data.Comments, cid)
		}
	}
	return s.saveLocked()
}

// DeleteComment deletes a comment (and its child replies if top-level) (admin governance).
func (s *Store) DeleteComment(commentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data.Comments[commentID]; !ok {
		return exitcode.NotFoundErr("COMMENT_NOT_FOUND", fmt.Sprintf("评论 %q 不存在", commentID))
	}
	delete(s.data.Comments, commentID)
	for cid, c := range s.data.Comments {
		if c.ParentCommentID == commentID {
			delete(s.data.Comments, cid)
		}
	}
	return s.saveLocked()
}
