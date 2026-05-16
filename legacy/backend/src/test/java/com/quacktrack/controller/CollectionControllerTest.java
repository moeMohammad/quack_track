package com.quacktrack.controller;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import com.quacktrack.dto.request.CreateCollectionRequest;
import com.quacktrack.dto.response.CollectionDetailResponse;
import com.quacktrack.dto.response.CollectionItemResponse;
import com.quacktrack.dto.response.CollectionMediaResponse;
import com.quacktrack.dto.response.CollectionSummaryResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.exception.GlobalExceptionHandler;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.CollectionService;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.server.ResponseStatusException;

class CollectionControllerTest {

    @Test
    void publicUserCollectionsReturnFolderSummaries() throws Exception {
        CollectionService service = org.mockito.Mockito.mock(CollectionService.class);
        CollectionController controller = new CollectionController(service);
        UserController userController = new UserController(
                org.mockito.Mockito.mock(com.quacktrack.service.UserProfileService.class),
                org.mockito.Mockito.mock(com.quacktrack.service.LibraryService.class),
                org.mockito.Mockito.mock(com.quacktrack.service.ReviewService.class),
                org.mockito.Mockito.mock(com.quacktrack.repository.UserRepository.class),
                service
        );
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller, userController)
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
        when(service.listUserCollections("duckfan", null)).thenReturn(List.of(summary(false)));

        mockMvc.perform(get("/api/users/duckfan/collections"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].name").value("Halloween"))
                .andExpect(jsonPath("$[0].slug").value("halloween"))
                .andExpect(jsonPath("$[0].itemCount").value(1))
                .andExpect(jsonPath("$[0].previewItems[0].title").value("The Quiet Hour"))
                .andExpect(jsonPath("$[0].ownedByViewer").value(false));
    }

    @Test
    void publicUserCollectionDetailReturnsOrderedItems() throws Exception {
        CollectionService service = org.mockito.Mockito.mock(CollectionService.class);
        CollectionController controller = new CollectionController(service);
        UserController userController = new UserController(
                org.mockito.Mockito.mock(com.quacktrack.service.UserProfileService.class),
                org.mockito.Mockito.mock(com.quacktrack.service.LibraryService.class),
                org.mockito.Mockito.mock(com.quacktrack.service.ReviewService.class),
                org.mockito.Mockito.mock(com.quacktrack.repository.UserRepository.class),
                service
        );
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(controller, userController)
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
        when(service.getUserCollection("duckfan", "halloween", null)).thenReturn(detail(false));

        mockMvc.perform(get("/api/users/duckfan/collections/halloween"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.name").value("Halloween"))
                .andExpect(jsonPath("$.description").value("Spooky picks"))
                .andExpect(jsonPath("$.items[0].title").value("The Quiet Hour"));
    }

    @Test
    void authenticatedViewerCanCreateCollection() throws Exception {
        UUID userId = UUID.randomUUID();
        CollectionService service = org.mockito.Mockito.mock(CollectionService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new CollectionController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
        when(service.createCollection(eq(userId), any(CreateCollectionRequest.class))).thenReturn(summary(true));

        mockMvc.perform(post("/api/collections")
                        .principal(new UsernamePasswordAuthenticationToken(
                                new SessionPrincipal(userId, "duck@example.com", "duckfan", "", null, null),
                                null,
                                List.of()
                        ))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"name\":\"Halloween\",\"description\":\"Spooky picks\"}"))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.slug").value("halloween"))
                .andExpect(jsonPath("$.ownedByViewer").value(true));

        verify(service).createCollection(eq(userId), any(CreateCollectionRequest.class));
    }

    @Test
    void ownerMutationRequiresAuthentication() throws Exception {
        CollectionService service = org.mockito.Mockito.mock(CollectionService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new CollectionController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(post("/api/collections").contentType(MediaType.APPLICATION_JSON).content("{\"name\":\"Halloween\"}"))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void nonOwnerMutationReturnsForbidden() throws Exception {
        UUID userId = UUID.randomUUID();
        UUID collectionId = UUID.randomUUID();
        CollectionService service = org.mockito.Mockito.mock(CollectionService.class);
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new CollectionController(service))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
        org.mockito.Mockito.doThrow(new ResponseStatusException(HttpStatus.FORBIDDEN, "Collection not found"))
                .when(service).deleteCollection(userId, collectionId);

        mockMvc.perform(delete("/api/collections/{collectionId}", collectionId)
                        .principal(new UsernamePasswordAuthenticationToken(
                                new SessionPrincipal(userId, "duck@example.com", "duckfan", "", null, null),
                                null,
                                List.of()
                        )))
                .andExpect(status().isForbidden());
    }

    private static CollectionSummaryResponse summary(boolean ownedByViewer) {
        return new CollectionSummaryResponse(
                UUID.fromString("11111111-1111-1111-1111-111111111111"),
                "Halloween",
                "halloween",
                "Spooky picks",
                1,
                List.of(media()),
                "2026-05-02T12:00Z",
                "2026-05-02T12:00Z",
                ownedByViewer,
                false,
                "public"
        );
    }

    private static CollectionDetailResponse detail(boolean ownedByViewer) {
        return new CollectionDetailResponse(
                UUID.fromString("11111111-1111-1111-1111-111111111111"),
                new UserSummaryResponse(
                        UUID.fromString("22222222-2222-2222-2222-222222222222"),
                        "duckfan",
                        null
                ),
                "Halloween",
                "halloween",
                "Spooky picks",
                1,
                List.of(new CollectionItemResponse(
                        UUID.fromString("33333333-3333-3333-3333-333333333333"),
                        "movie",
                        101,
                        "The Quiet Hour",
                        2026,
                        "/quiet.jpg",
                        "/quiet-bg.jpg",
                        0,
                        OffsetDateTime.parse("2026-05-02T12:00:00Z").toString()
                )),
                "2026-05-02T12:00Z",
                "2026-05-02T12:00Z",
                ownedByViewer,
                "public"
        );
    }

    private static CollectionMediaResponse media() {
        return new CollectionMediaResponse("movie", 101, "The Quiet Hour", 2026, "/quiet.jpg", "/quiet-bg.jpg");
    }
}
