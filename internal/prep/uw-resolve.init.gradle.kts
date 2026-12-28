// Underswell's Gradle preparation (spike-proven script): resolve every resolvable configuration of every project, and
// the build script classpaths, so that the dependency cache holds what an offline build needs. No project task runs.
allprojects {
    val confs = configurations
    val bsConfs = buildscript.configurations
    val path = this.path
    tasks.register("uwResolveAll") {
        doLast {
            (bsConfs.filter { it.isCanBeResolved }.map { "buildscript" to it } + confs.filter { it.isCanBeResolved }.map { "project" to it })
                .forEach { (kind, c) ->
                    try {
                        val n = c.resolve().size
                        println("uw-resolve: ok     $path $kind ${c.name} files=$n")
                    } catch (e: Exception) {
                        println("uw-resolve: FAILED $path $kind ${c.name}: ${e.message?.lineSequence()?.firstOrNull()}")
                    }
                }
        }
    }
}
