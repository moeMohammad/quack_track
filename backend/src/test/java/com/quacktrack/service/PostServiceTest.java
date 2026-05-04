package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.entity.PostEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.PostRepository;
import com.quacktrack.repository.UserRepository;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.http.HttpStatus;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class PostServiceTest {

    @Test
    void createPostPersistsTrimmedMarkdownBodyWithoutMedia() {
        PostRepository postRepository = mock(PostRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        PostService postService = new PostService(postRepository, userRepository);

        UUID userId = UUID.randomUUID();
        UserEntity actor = new UserEntity("duck@example.com", "Duck Fan", "", null, null);
        ReflectionTestUtils.setField(actor, "id", userId);
        ReflectionTestUtils.setField(actor, "role", "moderator");

        when(userRepository.findById(userId)).thenReturn(Optional.of(actor));
        when(postRepository.save(any(PostEntity.class))).thenAnswer(invocation -> {
            PostEntity post = invocation.getArgument(0);
            ReflectionTestUtils.setField(post, "id", UUID.randomUUID());
            return post;
        });

        FeedItemResponse response = postService.createPost(userId, "  **hello**  ");

        ArgumentCaptor<PostEntity> postCaptor = ArgumentCaptor.forClass(PostEntity.class);
        verify(postRepository).save(postCaptor.capture());

        PostEntity saved = postCaptor.getValue();
        assertEquals(userId, saved.getUserId());
        assertNull(saved.getMediaId());
        assertEquals("**hello**", saved.getBody());
        assertEquals("**hello**", response.body());
        assertEquals("post", response.feedItemType());
        assertNull(response.media());
        assertEquals("Duck Fan", response.actor().username());
        assertEquals("moderator", response.actor().role());
    }

    @Test
    void createPostRejectsBlankBodyAfterTrimming() {
        PostRepository postRepository = mock(PostRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        PostService postService = new PostService(postRepository, userRepository);

        UUID userId = UUID.randomUUID();

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> postService.createPost(userId, "   \n\t  ")
        );

        assertEquals(HttpStatus.BAD_REQUEST, error.getStatusCode());
        assertEquals("body must not be blank", error.getReason());
    }

    @Test
    void createPostRejectsBodiesLongerThan280Characters() {
        PostRepository postRepository = mock(PostRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        PostService postService = new PostService(postRepository, userRepository);

        UUID userId = UUID.randomUUID();
        String body = "a".repeat(281);

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> postService.createPost(userId, body)
        );

        assertEquals(HttpStatus.BAD_REQUEST, error.getStatusCode());
        assertEquals("body must be 280 characters or fewer", error.getReason());
    }
}
