package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertTrue;

import org.junit.jupiter.api.Test;

class ReviewServiceTest {

    @Test
    void wilsonScoreDiscountsTinyPerfectSamples() {
        double onePerfectVote = ReviewService.wilsonLowerBound(1, 0);
        double manyStrongVotes = ReviewService.wilsonLowerBound(90, 10);

        assertTrue(manyStrongVotes > onePerfectVote);
    }
}
