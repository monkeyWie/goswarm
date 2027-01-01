package hubui

// Windows may suppress all client-area animations. Keep essential progress
// visible at half speed without enabling any other motion.
const reducedRingPeriod = 2 * loadingRingPeriod
