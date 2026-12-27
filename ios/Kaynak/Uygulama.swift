import UIKit

@main
final class Uygulama: UIResponder, UIApplicationDelegate {
    func application(_ a: UIApplication, configurationForConnecting s: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let c = UISceneConfiguration(name: nil, sessionRole: s.role)
        c.delegateClass = Sahne.self
        return c
    }
}

final class Sahne: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func scene(_ s: UIScene, willConnectTo o: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let s = s as? UIWindowScene else { return }
        let w = UIWindow(windowScene: s), e = Ekran()
        w.rootViewController = e
        w.tintColor = UIColor(red: 0.07, green: 0.52, blue: 0.43, alpha: 1)
        window = w
        w.makeKeyAndVisible()
        e.al(options.urlContexts.map(\.url))
    }

    func scene(_ s: UIScene, openURLContexts u: Set<UIOpenURLContext>) {
        (window?.rootViewController as? Ekran)?.al(u.map(\.url))
    }
}
