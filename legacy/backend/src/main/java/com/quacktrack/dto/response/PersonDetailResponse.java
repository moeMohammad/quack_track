package com.quacktrack.dto.response;

import java.util.List;

public record PersonDetailResponse(
        Integer id,
        String name,
        String profilePath,
        String knownForDepartment,
        String biography,
        List<PersonCreditResponse> combinedCredits
) {
}
