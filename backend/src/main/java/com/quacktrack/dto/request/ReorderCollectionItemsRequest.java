package com.quacktrack.dto.request;

import java.util.List;
import java.util.UUID;

public record ReorderCollectionItemsRequest(
        List<UUID> itemIds
) {
}
