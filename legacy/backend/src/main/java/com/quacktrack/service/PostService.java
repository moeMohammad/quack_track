package com.quacktrack.service;

import com.quacktrack.dto.response.ActorSummaryResponse;
import com.quacktrack.dto.response.FeedItemResponse;
import com.quacktrack.entity.PostEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.repository.PostRepository;
import com.quacktrack.repository.UserRepository;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class PostService {

    private static final int MAX_POST_LENGTH = 280;

    private final PostRepository postRepository;
    private final UserRepository userRepository;

    public PostService(PostRepository postRepository, UserRepository userRepository) {
        this.postRepository = postRepository;
        this.userRepository = userRepository;
    }

    @Transactional
    public FeedItemResponse createPost(UUID userId, String rawBody) {
        String body = rawBody == null ? "" : rawBody.strip();
        if (body.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "body must not be blank");
        }
        if (body.length() > MAX_POST_LENGTH) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "body must be 280 characters or fewer");
        }

        UserEntity actor = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        PostEntity post = postRepository.save(new PostEntity(userId, null, body));

        return new FeedItemResponse(
                post.getId(),
                "post",
                new ActorSummaryResponse(actor.getId(), actor.getUsername(), actor.getAvatarUrl(), actor.getRole()),
                null,
                post.getBody(),
                null,
                null,
                null,
                null,
                post.getCreatedAt(),
                0,
                0,
                false
        );
    }
}
