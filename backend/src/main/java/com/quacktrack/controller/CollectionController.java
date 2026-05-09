package com.quacktrack.controller;

import com.quacktrack.dto.request.AddCollectionItemRequest;
import com.quacktrack.dto.request.CreateCollectionRequest;
import com.quacktrack.dto.request.ReorderCollectionItemsRequest;
import com.quacktrack.dto.request.UpdateCollectionRequest;
import com.quacktrack.dto.response.CollectionDetailResponse;
import com.quacktrack.dto.response.CollectionItemResponse;
import com.quacktrack.dto.response.CollectionSummaryResponse;
import com.quacktrack.security.SessionPrincipal;
import com.quacktrack.service.CollectionService;
import java.util.List;
import java.util.UUID;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/collections")
public class CollectionController {

    private final CollectionService collectionService;

    public CollectionController(CollectionService collectionService) {
        this.collectionService = collectionService;
    }

    @GetMapping
    public List<CollectionSummaryResponse> listMine(
            @RequestParam(value = "mediaType", required = false) String mediaType,
            @RequestParam(value = "tmdbId", required = false) Long tmdbId,
            @RequestParam(value = "mediaVariant", defaultValue = "main") String mediaVariant,
            Authentication authentication
    ) {
        return collectionService.listCurrentUserCollections(requireUserId(authentication), mediaType, tmdbId, mediaVariant);
    }

    @PostMapping
    public ResponseEntity<CollectionSummaryResponse> create(
            @RequestBody CreateCollectionRequest request,
            Authentication authentication
    ) {
        return ResponseEntity.status(HttpStatus.CREATED)
                .body(collectionService.createCollection(requireUserId(authentication), request));
    }

    @PatchMapping("/{collectionId}")
    public CollectionSummaryResponse update(
            @PathVariable UUID collectionId,
            @RequestBody UpdateCollectionRequest request,
            Authentication authentication
    ) {
        return collectionService.updateCollection(requireUserId(authentication), collectionId, request);
    }

    @DeleteMapping("/{collectionId}")
    public ResponseEntity<Void> delete(
            @PathVariable UUID collectionId,
            Authentication authentication
    ) {
        collectionService.deleteCollection(requireUserId(authentication), collectionId);
        return ResponseEntity.status(HttpStatus.NO_CONTENT).build();
    }

    @PostMapping("/{collectionId}/items")
    public CollectionItemResponse addItem(
            @PathVariable UUID collectionId,
            @RequestBody AddCollectionItemRequest request,
            Authentication authentication
    ) {
        return collectionService.addItem(requireUserId(authentication), collectionId, request);
    }

    @DeleteMapping("/{collectionId}/items/{itemId}")
    public ResponseEntity<Void> removeItem(
            @PathVariable UUID collectionId,
            @PathVariable UUID itemId,
            Authentication authentication
    ) {
        collectionService.removeItem(requireUserId(authentication), collectionId, itemId);
        return ResponseEntity.status(HttpStatus.NO_CONTENT).build();
    }

    @PutMapping("/{collectionId}/items/order")
    public CollectionDetailResponse reorderItems(
            @PathVariable UUID collectionId,
            @RequestBody ReorderCollectionItemsRequest request,
            Authentication authentication
    ) {
        return collectionService.reorderItems(requireUserId(authentication), collectionId, request);
    }

    private UUID requireUserId(Authentication authentication) {
        if (authentication == null || !(authentication.getPrincipal() instanceof SessionPrincipal principal)) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Authentication required");
        }
        return principal.userId();
    }
}
