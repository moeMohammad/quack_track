package com.quacktrack.controller;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.repository.UserRepository;
import com.quacktrack.service.CollectionService;
import com.quacktrack.service.LibraryService;
import com.quacktrack.service.ReviewService;
import com.quacktrack.service.UserProfileService;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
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

    private MockMvc mockMvc(UserProfileService userProfileService) {
        return MockMvcBuilders.standaloneSetup(new UserController(
                        userProfileService,
                        mock(LibraryService.class),
                        mock(ReviewService.class),
                        mock(UserRepository.class),
                        mock(CollectionService.class)
                ))
                .build();
    }
}
