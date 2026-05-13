package com.quacktrack.controller;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.LibraryItemDetailResponse;
import com.quacktrack.dto.response.LibraryStatusCountsResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.UserRepository;
import com.quacktrack.service.CollectionService;
import com.quacktrack.service.LibraryService;
import com.quacktrack.service.ReviewService;
import com.quacktrack.service.UserProfileService;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;

class UserControllerTest {

    @Test
    void searchUsersReturnsMatchingProfiles() throws Exception {
        UserProfileService userProfileService = mock(UserProfileService.class);
        MockMvc mockMvc = mockMvc(userProfileService);
        when(userProfileService.searchUsers("duck")).thenReturn(List.of(
                new UserSummaryResponse(
                        UUID.fromString("11111111-1111-1111-1111-111111111111"),
                        "Duck Fan",
                        "https://cdn.example.com/duck.webp"
                )
        ));

        mockMvc.perform(get("/api/users").param("q", "duck"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value("11111111-1111-1111-1111-111111111111"))
                .andExpect(jsonPath("$[0].username").value("Duck Fan"))
                .andExpect(jsonPath("$[0].avatarUrl").value("https://cdn.example.com/duck.webp"));
    }

    @Test
    void followingEndpointReturnsUsersTheProfileFollows() throws Exception {
        UserProfileService userProfileService = mock(UserProfileService.class);
        MockMvc mockMvc = mockMvc(userProfileService);
        when(userProfileService.listFollowing("duckfan")).thenReturn(List.of(
                new UserSummaryResponse(
                        UUID.fromString("22222222-2222-2222-2222-222222222222"),
                        "Goose Fan",
                        null
                )
        ));

        mockMvc.perform(get("/api/users/duckfan/following"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value("22222222-2222-2222-2222-222222222222"))
                .andExpect(jsonPath("$[0].username").value("Goose Fan"));
    }

    @Test
    void followersEndpointReturnsUsersFollowingTheProfile() throws Exception {
        UserProfileService userProfileService = mock(UserProfileService.class);
        MockMvc mockMvc = mockMvc(userProfileService);
        when(userProfileService.listFollowers("duckfan")).thenReturn(List.of(
                new UserSummaryResponse(
                        UUID.fromString("33333333-3333-3333-3333-333333333333"),
                        "Heron Fan",
                        null
                )
        ));

        mockMvc.perform(get("/api/users/duckfan/followers"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value("33333333-3333-3333-3333-333333333333"))
                .andExpect(jsonPath("$[0].username").value("Heron Fan"));
    }

    @Test
    void libraryCountsEndpointReturnsMediaStatusCounts() throws Exception {
        UUID userId = UUID.fromString("11111111-1111-1111-1111-111111111111");
        UserRepository userRepository = mock(UserRepository.class);
        LibraryService libraryService = mock(LibraryService.class);
        MockMvc mockMvc = mockMvc(mock(UserProfileService.class), libraryService, userRepository);
        when(userRepository.findByUsernameIgnoreCase("duckfan")).thenReturn(Optional.of(activeUser(userId)));
        when(libraryService.countsForUser(userId, MediaKind.tv)).thenReturn(
                new LibraryStatusCountsResponse(63, 2, 55, 4, 1, 1)
        );

        mockMvc.perform(get("/api/users/duckfan/library/counts").param("mediaType", "tv"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.all").value(63))
                .andExpect(jsonPath("$.watching").value(2))
                .andExpect(jsonPath("$.completed").value(55))
                .andExpect(jsonPath("$.planning").value(4))
                .andExpect(jsonPath("$.paused").value(1))
                .andExpect(jsonPath("$.dropped").value(1));

        verify(libraryService).countsForUser(userId, MediaKind.tv);
    }

    @Test
    void libraryPageEndpointForwardsPagingAndSortingOptions() throws Exception {
        UUID userId = UUID.fromString("11111111-1111-1111-1111-111111111111");
        UserRepository userRepository = mock(UserRepository.class);
        LibraryService libraryService = mock(LibraryService.class);
        MockMvc mockMvc = mockMvc(mock(UserProfileService.class), libraryService, userRepository);
        when(userRepository.findByUsernameIgnoreCase("duckfan")).thenReturn(Optional.of(activeUser(userId)));
        when(libraryService.pageForUser(
                userId,
                MediaKind.movie,
                LibraryStatus.completed,
                "release",
                "asc",
                2,
                50
        )).thenReturn(new PagedResponse<>(
                List.of(libraryItem("movie", 101, "The Quiet Hour", "completed")),
                2,
                50,
                101,
                3,
                true
        ));

        mockMvc.perform(get("/api/users/duckfan/library/page")
                        .param("mediaType", "movie")
                        .param("status", "completed")
                        .param("page", "2")
                        .param("size", "50")
                        .param("sort", "release")
                        .param("direction", "asc"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.content[0].title").value("The Quiet Hour"))
                .andExpect(jsonPath("$.page").value(2))
                .andExpect(jsonPath("$.size").value(50))
                .andExpect(jsonPath("$.totalElements").value(101))
                .andExpect(jsonPath("$.totalPages").value(3))
                .andExpect(jsonPath("$.last").value(true));

        verify(libraryService).pageForUser(
                userId,
                MediaKind.movie,
                LibraryStatus.completed,
                "release",
                "asc",
                2,
                50
        );
    }

    private MockMvc mockMvc(UserProfileService userProfileService) {
        return mockMvc(userProfileService, mock(LibraryService.class), mock(UserRepository.class));
    }

    private MockMvc mockMvc(
            UserProfileService userProfileService,
            LibraryService libraryService,
            UserRepository userRepository
    ) {
        return MockMvcBuilders.standaloneSetup(new UserController(
                        userProfileService,
                        libraryService,
                        mock(ReviewService.class),
                        userRepository,
                        mock(CollectionService.class)
                ))
                .build();
    }

    private UserEntity activeUser(UUID userId) {
        UserEntity user = new UserEntity("duck@example.com", "duckfan", "", null, null);
        ReflectionTestUtils.setField(user, "id", userId);
        return user;
    }

    private LibraryItemDetailResponse libraryItem(String mediaType, long tmdbId, String title, String status) {
        return new LibraryItemDetailResponse(
                mediaType,
                tmdbId,
                title,
                2026,
                "2026-01-18",
                "/poster.jpg",
                null,
                7.5,
                status,
                false,
                8.0,
                "2026-01-01T00:00:00Z",
                "2026-01-18T00:00:00Z",
                "2026-02-01T00:00:00Z",
                List.of(),
                0,
                0,
                null,
                List.of()
        );
    }
}
